package worker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"bugcode-shield/internal/crypto"
	"bugcode-shield/internal/finding"
	"bugcode-shield/internal/live"
	"bugcode-shield/internal/queue"
	"bugcode-shield/internal/scan"
	"bugcode-shield/internal/scanning"
	"bugcode-shield/internal/source"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
)

type Config struct {
	Workspace     string
	HostWorkspace string
	HostCache     string
	Network       string
	EncKey        []byte
	Bucket        string
	SonarURL      string
	SonarPassword string
}

type Worker struct {
	pool     *pgxpool.Pool
	minio    *minio.Client
	scans    *scan.Service
	findings *finding.Service
	events   *live.Hub
	cfg      Config
	logger   *slog.Logger
	runner   scanning.Runner
}

func New(pool *pgxpool.Pool, mc *minio.Client, scans *scan.Service, findings *finding.Service, events *live.Hub, cfg Config, logger *slog.Logger) *Worker {
	return &Worker{
		pool:     pool,
		minio:    mc,
		scans:    scans,
		findings: findings,
		events:   events,
		cfg:      cfg,
		logger:   logger,
		runner: scanning.Runner{
			HostWorkspace: cfg.HostWorkspace,
			HostCache:     cfg.HostCache,
			Network:       cfg.Network,
			Timeout:       15 * time.Minute,
			SonarURL:      cfg.SonarURL,
			SonarPassword: cfg.SonarPassword,
		},
	}
}

func (w *Worker) Handle(ctx context.Context, job queue.ScanJob) error {
	w.logger.Info("scan job received", "scan_id", job.ScanID)
	var status string
	if err := w.pool.QueryRow(ctx, `SELECT status FROM scans WHERE id=$1`, job.ScanID).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	// A job can be delivered twice, so a finished scan is not run again.
	if status == "CANCELLED" || status == "COMPLETED" || status == "FAILED" {
		return nil
	}

	_ = w.scans.UpdateStatus(ctx, job.ScanID, "PREPARING", nil)
	w.log(ctx, job.ScanID, "", "info", "Preparing source")

	workDir := filepath.Join(w.cfg.Workspace, job.ScanID)
	srcDir := filepath.Join(workDir, "src")
	outDir := filepath.Join(workDir, "out")
	_ = os.RemoveAll(workDir)
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return w.fail(ctx, job.ScanID, err)
	}
	if err := os.MkdirAll(outDir, 0o777); err != nil {
		return w.fail(ctx, job.ScanID, err)
	}
	_ = os.Chmod(workDir, 0o755)
	_ = os.Chmod(outDir, 0o777)
	defer os.RemoveAll(workDir)

	projectID, scanners, hostSrc, copied, sourceDesc, err := w.materializeSource(ctx, job.ScanID, srcDir)
	if err != nil {
		return w.fail(ctx, job.ScanID, err)
	}
	w.log(ctx, job.ScanID, "", "info", "Source ready: "+sourceDesc)
	if copied {
		_ = filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() {
				_ = os.Chmod(path, 0o755)
			} else if info.Mode().IsRegular() {
				_ = os.Chmod(path, 0o644)
			}
			return nil
		})
	}

	if cancelled(ctx, w.pool, job.ScanID) {
		return nil
	}
	_ = w.scans.UpdateStatus(ctx, job.ScanID, "RUNNING", nil)
	w.log(ctx, job.ScanID, "", "info", "Running "+strings.Join(scanners, ", ")+". Large folders can take several minutes.")

	if hostSrc == "" {
		hostSrc = filepath.Join(w.cfg.HostWorkspace, job.ScanID, "src")
	}
	if skipped := source.FindSkipDirRelPaths(hostSrc); len(skipped) > 0 {
		w.log(ctx, job.ScanID, "", "info", fmt.Sprintf("Excluding %d generated directories (node_modules, vendor, target, dist, .venv, .git, …) across all languages", len(skipped)))
	}
	hostOut := filepath.Join(w.cfg.HostWorkspace, job.ScanID, "out")

	runCtx, stopRun := watchCancel(ctx, w.pool, job.ScanID)
	defer stopRun()

	first, second := splitScanWaves(scanners)
	total := 0
	if len(first) > 0 {
		if len(first) > 1 {
			w.log(ctx, job.ScanID, "", "info", "Starting "+strings.Join(first, ", ")+" together, then SonarQube if selected")
		}
		n, err := w.runScannerBatch(runCtx, job.ScanID, projectID, hostSrc, hostOut, outDir, first)
		if err != nil {
			return w.fail(ctx, job.ScanID, err)
		}
		total += n
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if cancelled(ctx, w.pool, job.ScanID) || runCtx.Err() != nil {
		return nil
	}
	if len(second) > 0 {
		if len(first) > 0 {
			w.log(ctx, job.ScanID, "", "info", "CLI scanners finished; starting SonarQube")
		}
		n, err := w.runScannerBatch(runCtx, job.ScanID, projectID, hostSrc, hostOut, outDir, second)
		if err != nil {
			return w.fail(ctx, job.ScanID, err)
		}
		total += n
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if cancelled(ctx, w.pool, job.ScanID) {
		return nil
	}
	_ = w.scans.UpdateStatus(ctx, job.ScanID, "COMPLETED", nil)
	w.log(ctx, job.ScanID, "", "info", fmt.Sprintf("Scan completed with %d findings", total))
	return nil
}

func splitScanWaves(scanners []string) (first, second []string) {
	for _, name := range scanners {
		if name == "sonarqube" {
			second = append(second, name)
			continue
		}
		first = append(first, name)
	}
	return first, second
}

func watchCancel(parent context.Context, pool *pgxpool.Pool, scanID string) (context.Context, context.CancelFunc) {
	runCtx, cancel := context.WithCancel(parent)
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if cancelled(parent, pool, scanID) {
					cancel()
					return
				}
			}
		}
	}()
	return runCtx, cancel
}

func (w *Worker) runScannerBatch(ctx context.Context, scanID, projectID, hostSrc, hostOut, localOut string, scanners []string) (int, error) {
	var (
		mu    sync.Mutex
		total int
		fatal error
	)
	var wg sync.WaitGroup
	for _, scanner := range scanners {
		scanner := scanner
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := w.runOne(ctx, scanID, projectID, hostSrc, hostOut, localOut, scanner)
			mu.Lock()
			defer mu.Unlock()
			total += n
			if err != nil && fatal == nil {
				fatal = err
			}
		}()
	}
	wg.Wait()
	return total, fatal
}

func (w *Worker) runOne(ctx context.Context, scanID, projectID, hostSrc, hostOut, localOut, scanner string) (int, error) {
	if ctx.Err() != nil || cancelled(ctx, w.pool, scanID) {
		return 0, nil
	}
	w.log(ctx, scanID, scanner, "info", "Starting scanner")
	if scanner == "sonarqube" {
		w.log(ctx, scanID, scanner, "info", "Waiting for local SonarQube, then running sonar-scanner. First start can take a few minutes.")
	}
	scannerLocalOut := filepath.Join(localOut, scanner)
	scannerHostOut := filepath.Join(hostOut, scanner)
	res := w.runner.Run(ctx, scanner, scanID, hostSrc, scannerHostOut, scannerLocalOut)
	if res.Log != "" {
		w.log(ctx, scanID, scanner, "info", res.Log)
	}
	if len(res.Output) == 0 && res.Err != nil {
		w.log(ctx, scanID, scanner, "error", "Scanner failed: "+safeErr(res.Err))
		return 0, nil
	}
	if res.Err != nil {
		w.log(ctx, scanID, scanner, "info", "Scanner reported issues; ingesting available findings")
	}
	parsed := parse(scanner, scanID, projectID, res.Output)
	if err := w.findings.InsertAll(ctx, parsed); err != nil {
		return 0, err
	}
	w.log(ctx, scanID, scanner, "info", fmt.Sprintf("Collected %d findings", len(parsed)))
	return len(parsed), nil
}

func parse(scanner, scanID, projectID string, raw []byte) []finding.Finding {
	switch scanner {
	case "semgrep":
		return scanning.ParseSemgrep(scanID, projectID, raw)
	case "trivy":
		return scanning.ParseTrivy(scanID, projectID, raw)
	case "gitleaks":
		return scanning.ParseGitleaks(scanID, projectID, raw)
	case "dependency-check":
		return scanning.ParseDependencyCheck(scanID, projectID, raw)
	case "sonarqube":
		return scanning.ParseSonarQube(scanID, projectID, raw)
	default:
		return nil
	}
}

func (w *Worker) materializeSource(ctx context.Context, scanID, srcDir string) (projectID string, scanners []string, hostSrc string, copied bool, desc string, err error) {
	var sourceID, kind string
	var storageKey, githubRepo, githubRef, localPath *string
	var token []byte
	err = w.pool.QueryRow(ctx, `
		SELECT s.project_id::text, s.scanners, src.id::text, src.kind, src.storage_key, src.github_repo, src.github_ref, src.local_path, src.token_ciphertext
		FROM scans s
		JOIN project_sources src ON src.id = s.source_id
		WHERE s.id=$1
	`, scanID).Scan(&projectID, &scanners, &sourceID, &kind, &storageKey, &githubRepo, &githubRef, &localPath, &token)
	if err != nil {
		return "", nil, "", false, "", err
	}
	if localPath != nil && strings.TrimSpace(*localPath) != "" && (kind == "local" || kind == "zip") {
		desc = "folder " + *localPath + " (scanned in place on this computer)"
		w.log(ctx, scanID, "", "info", "Scanning in place from "+*localPath)
		return projectID, scanners, *localPath, false, desc, nil
	}
	switch kind {
	case "zip", "files":
		if storageKey == nil {
			return "", nil, "", false, "", fmt.Errorf("source archive missing")
		}
		obj, err := w.minio.GetObject(ctx, w.cfg.Bucket, *storageKey, minio.GetObjectOptions{})
		if err != nil {
			return "", nil, "", false, "", err
		}
		defer obj.Close()
		raw, err := io.ReadAll(obj)
		if err != nil {
			return "", nil, "", false, "", err
		}
		if _, err := source.SafeExtractZip(bytes.NewReader(raw), int64(len(raw)), srcDir); err != nil {
			return "", nil, "", false, "", err
		}
		count, _, _ := source.CountScanFiles(srcDir)
		return projectID, scanners, "", true, fmt.Sprintf("extracted archive (%d files)", count), nil
	case "github":
		if githubRepo == nil {
			return "", nil, "", false, "", fmt.Errorf("github repository missing")
		}
		ref := "main"
		if githubRef != nil && *githubRef != "" {
			ref = *githubRef
		}
		repo := source.NormalizeGitHubRepo(*githubRepo)
		plain, decErr := crypto.Decrypt(w.cfg.EncKey, token)
		if decErr != nil {
			return "", nil, "", false, "", fmt.Errorf("github token cannot be decrypted; connect the repository again")
		}
		w.log(ctx, scanID, "", "info", "Cloning github.com/"+repo+"@"+ref+" into an isolated scan workspace")
		commit, cloneErr := source.CloneGitHub(ctx, repo, ref, string(plain), srcDir)
		if cloneErr != nil {
			w.logger.Error("github clone failed", "scan_id", scanID)
			return "", nil, "", false, "", cloneErr
		}
		if commit != "" {
			_, _ = w.pool.Exec(ctx, `UPDATE project_sources SET commit_sha=$2 WHERE id=$1`, sourceID, commit)
		}
		count, _, _ := source.CountScanFiles(srcDir)
		w.log(ctx, scanID, "", "info", fmt.Sprintf("Cloned %d files from github.com/%s", count, repo))
		return projectID, scanners, "", true, fmt.Sprintf("github.com/%s@%s (%d files)", repo, ref, count), nil
	default:
		return "", nil, "", false, "", fmt.Errorf("unknown source kind")
	}
}

func (w *Worker) fail(ctx context.Context, scanID string, err error) error {
	// The worker is stopping. Returning the error puts the job back in the queue
	// instead of recording a failure the user did not cause.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	msg := safeErr(err)
	_ = w.scans.UpdateStatus(ctx, scanID, "FAILED", &msg)
	w.log(ctx, scanID, "", "error", msg)
	return nil
}

func (w *Worker) log(ctx context.Context, scanID, scanner, level, message string) {
	var scannerArg any
	if scanner == "" {
		scannerArg = nil
	} else {
		scannerArg = scanner
	}
	_, _ = w.pool.Exec(ctx, `INSERT INTO scan_logs (scan_id, scanner, level, message) VALUES ($1,$2,$3,$4)`, scanID, scannerArg, level, message)
	if w.events != nil {
		w.events.Publish(ctx, live.Event{Type: "log", ScanID: scanID})
	}
}

func (w *Worker) Logs(ctx context.Context, scanID string) ([]map[string]any, error) {
	rows, err := w.pool.Query(ctx, `SELECT scanner, level, message, created_at FROM scan_logs WHERE scan_id=$1 ORDER BY id ASC`, scanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var scanner *string
		var level, message string
		var created time.Time
		if err := rows.Scan(&scanner, &level, &message, &created); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{
			"scanner":    scanner,
			"level":      level,
			"message":    message,
			"created_at": created,
		})
	}
	return items, nil
}

func cancelled(ctx context.Context, pool *pgxpool.Pool, scanID string) bool {
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM scans WHERE id=$1`, scanID).Scan(&status); err != nil {
		return false
	}
	return status == "CANCELLED"
}

var tokenInURL = regexp.MustCompile(`x-access-token:[^@\s]*@?`)

func safeErr(err error) string {
	if err == nil {
		return "unknown error"
	}
	msg := err.Error()
	msg = tokenInURL.ReplaceAllString(msg, "x-access-token:[redacted]@")
	if len(msg) > 400 {
		return msg[:400]
	}
	return msg
}
