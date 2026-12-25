package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bugcode-shield/internal/finding"
	"bugcode-shield/internal/httputil"
	"bugcode-shield/internal/org"
	"bugcode-shield/internal/settings"
	"bugcode-shield/internal/source"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
)

type Config struct {
	AgentURL      string
	AgentToken    string
	Workspace     string
	HostWorkspace string
	OllamaBaseURL string
	OllamaModel   string
	MaxSteps      int
	MaxRetries    int
	Temperature   float64
	Bucket        string
	EncKey        []byte
}

type Service struct {
	pool          *pgxpool.Pool
	orgs          *org.Service
	findings      *finding.Service
	settings      *settings.Service
	minio         *minio.Client
	bucket        string
	encKey        []byte
	paths         source.Paths
	client        *agentClient
	cfg           Config
	workspace     string
	hostWorkspace string
}

func New(pool *pgxpool.Pool, orgs *org.Service, findings *finding.Service, creds *settings.Service, mc *minio.Client, paths source.Paths, cfg Config) *Service {
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = 20
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = 3
	}
	return &Service{
		pool:          pool,
		orgs:          orgs,
		findings:      findings,
		settings:      creds,
		minio:         mc,
		bucket:        cfg.Bucket,
		encKey:        cfg.EncKey,
		paths:         paths,
		client:        newAgentClient(cfg.AgentURL, cfg.AgentToken),
		cfg:           cfg,
		workspace:     cfg.Workspace,
		hostWorkspace: cfg.HostWorkspace,
	}
}

type Job struct {
	ID           string         `json:"id"`
	FindingID    string         `json:"finding_id"`
	ScanID       string         `json:"scan_id"`
	ProjectID    string         `json:"project_id"`
	Kind         string         `json:"kind"`
	State        string         `json:"state"`
	Attempt      int            `json:"attempt"`
	MaxRetries   int            `json:"max_retries"`
	ErrorMessage string         `json:"error_message,omitempty"`
	Result       map[string]any `json:"result"`
	OriginKind   string         `json:"origin_kind,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	FinishedAt   *time.Time     `json:"finished_at,omitempty"`
}

type JobEvent struct {
	ID        int64          `json:"id"`
	State     string         `json:"state,omitempty"`
	Level     string         `json:"level"`
	Message   string         `json:"message"`
	Payload   map[string]any `json:"payload,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

func (s *Service) ingestEvent(ctx context.Context, ev Event) {
	if ev.JobID == "" {
		return
	}
	payload, _ := json.Marshal(ev.Payload)
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO agent_job_events (job_id, state, level, message, payload)
		VALUES ($1,$2,$3,$4,$5)
	`, ev.JobID, nullStr(ev.State), defaultLevel(ev.Level), ev.Message, json.RawMessage(payload))
	if ev.State != "" {
		finished := terminal(ev.State)
		if ev.Type == "result" && ev.Payload != nil {
			raw, _ := json.Marshal(ev.Payload)
			_, _ = s.pool.Exec(ctx, `UPDATE agent_jobs SET state=$2, result=$3, error_message=$4, updated_at=now(), finished_at=CASE WHEN $5 THEN now() ELSE finished_at END WHERE id=$1 AND state NOT IN ('CANCELLED','REJECTED','COMPLETED')`,
				ev.JobID, ev.State, raw, ev.Message, finished)
			return
		}
		_, _ = s.pool.Exec(ctx, `UPDATE agent_jobs SET state=$2, error_message=CASE WHEN $3 IN ('FAILED') THEN $4 ELSE error_message END, updated_at=now(), finished_at=CASE WHEN $5 THEN now() ELSE finished_at END WHERE id=$1 AND state NOT IN ('CANCELLED','REJECTED','COMPLETED')`,
			ev.JobID, ev.State, ev.State, ev.Message, finished)
	}
}

func (s *Service) loadJob(ctx context.Context, userID, jobID string) (Job, error) {
	var j Job
	var result []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, finding_id::text, scan_id::text, project_id::text, kind, state, attempt, max_retries,
		       COALESCE(error_message,''), result, COALESCE(origin_kind,''), created_at, updated_at, finished_at
		FROM agent_jobs WHERE id=$1
	`, jobID).Scan(&j.ID, &j.FindingID, &j.ScanID, &j.ProjectID, &j.Kind, &j.State, &j.Attempt, &j.MaxRetries, &j.ErrorMessage, &result, &j.OriginKind, &j.CreatedAt, &j.UpdatedAt, &j.FinishedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Job{}, httputil.ErrNotFound
		}
		return Job{}, err
	}
	_ = json.Unmarshal(result, &j.Result)
	if j.Result == nil {
		j.Result = map[string]any{}
	}
	if _, err := s.orgs.RequireProjectAccess(ctx, userID, j.ProjectID, false); err != nil {
		return Job{}, err
	}
	return j, nil
}

func (s *Service) llmConfig(ctx context.Context, userID string) (base, model string, err error) {
	base, model = s.cfg.OllamaBaseURL, s.cfg.OllamaModel
	if s.settings == nil {
		return base, model, nil
	}
	view, err := s.settings.AI(ctx, userID)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(view.OllamaBaseURL) != "" {
		base = strings.TrimRight(view.OllamaBaseURL, "/")
	}
	if strings.TrimSpace(view.OllamaModel) != "" {
		model = view.OllamaModel
	}
	if base == "" {
		base = "http://127.0.0.1:11434"
	}
	if model == "" {
		model = "mistral:latest"
	}
	return base, model, nil
}

func (s *Service) payload(jobID, workspace, hostWS string, f finding.Finding, scanners []string, userID string) (map[string]any, error) {
	base, model, err := s.llmConfig(context.Background(), userID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"job_id":          jobID,
		"workspace":       workspace,
		"host_workspace":  hostWS,
		"scanners":        scanners,
		"model":           model,
		"ollama_base_url": base,
		"max_steps":       s.cfg.MaxSteps,
		"max_retries":     s.cfg.MaxRetries,
		"temperature":     s.cfg.Temperature,
		"finding": map[string]any{
			"id":          f.ID,
			"scan_id":     f.ScanID,
			"project_id":  f.ProjectID,
			"scanner":     f.Scanner,
			"rule_id":     f.RuleID,
			"title":       f.Title,
			"description": f.Description,
			"severity":    f.Severity,
			"category":    f.Category,
			"file_path":   f.FilePath,
			"start_line":  f.StartLine,
			"end_line":    f.EndLine,
			"snippet":     f.Snippet,
			"fingerprint": f.Fingerprint,
			"cwe":         f.CWE,
			"cve":         f.CVE,
			"remediation": f.Remediation,
		},
	}, nil
}

func (s *Service) createJob(ctx context.Context, userID, kind string, f finding.Finding) (Job, materialized, error) {
	id := uuid.NewString()
	mat, err := s.materialize(ctx, f.ScanID, id)
	if err != nil {
		s.removeWorkspace(id)
		return Job{}, materialized{}, fmt.Errorf("materialize: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO agent_jobs (id, finding_id, scan_id, project_id, user_id, kind, state, max_retries, workspace_path, host_workspace, origin_kind, origin_path, origin_revision)
		VALUES ($1,$2,$3,$4,$5,$6,'PENDING',$7,$8,$9,$10,$11,$12)
	`, id, f.ID, f.ScanID, f.ProjectID, userID, kind, s.cfg.MaxRetries, filepath.Join(s.workspace, id, "workspace"), mat.HostWorkspace, mat.OriginKind, nullStr(mat.OriginPath), mat.Revision)
	if err != nil {
		s.removeWorkspace(id)
		if strings.Contains(strings.ToLower(err.Error()), "agent_jobs_active_remediate") {
			return Job{}, materialized{}, fmt.Errorf("a remediation job is already running for this finding")
		}
		return Job{}, materialized{}, fmt.Errorf("insert job: %w", err)
	}
	_, _ = s.pool.Exec(ctx, `INSERT INTO agent_audit_logs (job_id, user_id, action, detail) VALUES ($1,$2,$3,$4)`, id, userID, "create_"+kind, []byte(`{}`))
	job, err := s.loadJob(ctx, userID, id)
	if err != nil {
		return Job{}, mat, fmt.Errorf("load job: %w", err)
	}
	return job, mat, nil
}

func (s *Service) listEvents(ctx context.Context, jobID string) ([]JobEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, COALESCE(state,''), level, message, payload, created_at
		FROM agent_job_events WHERE job_id=$1 ORDER BY id ASC
	`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]JobEvent, 0)
	for rows.Next() {
		var ev JobEvent
		var payload []byte
		if err := rows.Scan(&ev.ID, &ev.State, &ev.Level, &ev.Message, &payload, &ev.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(payload, &ev.Payload)
		items = append(items, ev)
	}
	return items, nil
}

func terminal(state string) bool {
	switch state {
	case "COMPLETED", "FAILED", "CANCELLED", "ROLLED_BACK", "REJECTED":
		return true
	default:
		return false
	}
}

func defaultLevel(v string) string {
	if v == "" {
		return "info"
	}
	return v
}

func nullStr(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

func (s *Service) removeWorkspace(jobID string) {
	_ = os.RemoveAll(filepath.Join(s.workspace, jobID))
}
