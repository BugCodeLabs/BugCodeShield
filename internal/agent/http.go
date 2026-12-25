package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"bugcode-shield/internal/auth"
	"bugcode-shield/internal/httputil"

	"github.com/go-chi/chi/v5"
)

func (s *Service) Explain(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	findingID := chi.URLParam(r, "findingID")
	f, err := s.findings.Get(r.Context(), userID, findingID)
	if err != nil {
		httputil.WriteAppError(w, err)
		return
	}
	if err := s.requireOllama(r.Context()); err != nil {
		httputil.Error(w, http.StatusServiceUnavailable, "ai_disabled", explainUnavailable(err))
		return
	}
	job, mat, err := s.createJob(r.Context(), userID, "explain", f)
	if err != nil {
		slog.Error("agent explain workspace", "error", err, "finding_id", findingID)
		httputil.Error(w, http.StatusInternalServerError, "internal", "Could not prepare an isolated workspace for Ask AI")
		return
	}
	// The copy of the source is only needed while the agent reads it.
	defer s.removeWorkspace(job.ID)
	payload, err := s.payload(job.ID, joinWorkspace(s.workspace, job.ID), mat.HostWorkspace, f, mat.Scanners, userID)
	if err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	result, err := s.client.Explain(r.Context(), payload)
	if err != nil {
		_, _ = s.pool.Exec(r.Context(), `UPDATE agent_jobs SET state='FAILED', error_message=$2, finished_at=now(), updated_at=now() WHERE id=$1`, job.ID, err.Error())
		httputil.Error(w, http.StatusBadGateway, "ai_error", err.Error())
		return
	}
	raw, _ := json.Marshal(result)
	_, _ = s.pool.Exec(r.Context(), `UPDATE agent_jobs SET state='COMPLETED', result=$2, finished_at=now(), updated_at=now() WHERE id=$1`, job.ID, raw)
	suggested := result["suggested_fix"]
	if suggested == nil || strings.TrimSpace(fmt.Sprint(suggested)) == "" {
		suggested = result["remediation_strategy"]
	}
	httputil.JSON(w, http.StatusOK, map[string]any{
		"finding_id":           f.ID,
		"job_id":               job.ID,
		"source":               result["source"],
		"disclaimer":           "This is a suggested edit. BugCode Shield does not change your files.",
		"explanation":          result["explanation"],
		"suggested_fix":        suggested,
		"file_path":            result["file_path"],
		"start_line":           result["start_line"],
		"end_line":             result["end_line"],
		"original":             result["original"],
		"suggested":            result["suggested"],
		"remediation_strategy": suggested,
		"model":                result["model"],
	})
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	JobID      string        `json:"job_id"`
	Message    string        `json:"message"`
	History    []chatMessage `json:"history"`
	Suggestion struct {
		FilePath  string `json:"file_path"`
		StartLine int    `json:"start_line"`
		Original  string `json:"original"`
		Suggested string `json:"suggested"`
	} `json:"suggestion"`
}

func (s *Service) Chat(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	findingID := chi.URLParam(r, "findingID")
	var req chatRequest
	if err := httputil.Decode(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "validation", "Invalid JSON body")
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		httputil.Error(w, http.StatusBadRequest, "validation", "Write a message to correct or revalidate the suggestion")
		return
	}
	f, err := s.findings.Get(r.Context(), userID, findingID)
	if err != nil {
		httputil.WriteAppError(w, err)
		return
	}
	if err := s.requireOllama(r.Context()); err != nil {
		httputil.Error(w, http.StatusServiceUnavailable, "ai_disabled", explainUnavailable(err))
		return
	}
	jobID := strings.TrimSpace(req.JobID)
	workspace := ""
	hostWS := ""
	if jobID != "" {
		if !httputil.ValidID(jobID) {
			httputil.Error(w, http.StatusBadRequest, "validation", "job_id is not valid")
			return
		}
		job, loadErr := s.loadJob(r.Context(), userID, jobID)
		if loadErr != nil {
			writeJobErr(w, loadErr)
			return
		}
		if job.FindingID != f.ID {
			httputil.Error(w, http.StatusBadRequest, "validation", "This chat does not belong to the selected issue")
			return
		}
		_ = s.pool.QueryRow(r.Context(), `SELECT COALESCE(workspace_path,''), COALESCE(host_workspace,'') FROM agent_jobs WHERE id=$1`, jobID).Scan(&workspace, &hostWS)
	}
	if workspace == "" {
		job, mat, createErr := s.createJob(r.Context(), userID, "explain", f)
		if createErr != nil {
			slog.Error("agent chat workspace", "error", createErr, "finding_id", findingID)
			httputil.Error(w, http.StatusInternalServerError, "internal", "Could not prepare an isolated workspace for Ask AI")
			return
		}
		defer s.removeWorkspace(job.ID)
		jobID = job.ID
		workspace = joinWorkspace(s.workspace, job.ID)
		hostWS = mat.HostWorkspace
	}
	payload, err := s.payload(jobID, workspace, hostWS, f, []string{}, userID)
	if err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	history := make([]map[string]string, 0, len(req.History))
	for _, item := range req.History {
		role := strings.ToLower(strings.TrimSpace(item.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}
		history = append(history, map[string]string{"role": role, "content": content})
	}
	payload["message"] = req.Message
	payload["history"] = history
	payload["suggestion"] = map[string]any{
		"file_path":  req.Suggestion.FilePath,
		"start_line": req.Suggestion.StartLine,
		"original":   req.Suggestion.Original,
		"suggested":  req.Suggestion.Suggested,
	}
	result, err := s.client.Chat(r.Context(), payload)
	if err != nil {
		httputil.Error(w, http.StatusBadGateway, "ai_error", err.Error())
		return
	}
	raw, _ := json.Marshal(result)
	_, _ = s.pool.Exec(r.Context(), `UPDATE agent_jobs SET result=$2, updated_at=now() WHERE id=$1`, jobID, raw)
	_, _ = s.pool.Exec(r.Context(), `INSERT INTO agent_audit_logs (job_id, user_id, action, detail) VALUES ($1,$2,'chat',$3)`, jobID, userID, []byte(`{}`))
	httputil.JSON(w, http.StatusOK, map[string]any{
		"finding_id":    f.ID,
		"job_id":        jobID,
		"reply":         result["reply"],
		"explanation":   result["explanation"],
		"file_path":     result["file_path"],
		"start_line":    result["start_line"],
		"end_line":      result["end_line"],
		"original":      result["original"],
		"suggested":     result["suggested"],
		"suggested_fix": result["suggested_fix"],
		"model":         result["model"],
	})
}

func (s *Service) Remediate(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	findingID := chi.URLParam(r, "findingID")
	f, err := s.findings.Get(r.Context(), userID, findingID)
	if err != nil {
		httputil.WriteAppError(w, err)
		return
	}
	if _, err := s.orgs.RequireProjectAccess(r.Context(), userID, f.ProjectID, true); err != nil {
		httputil.WriteAppError(w, err)
		return
	}
	if err := s.requireOllama(r.Context()); err != nil {
		httputil.Error(w, http.StatusServiceUnavailable, "ai_disabled", explainUnavailable(err))
		return
	}
	job, mat, err := s.createJob(r.Context(), userID, "remediate", f)
	if err != nil {
		if strings.Contains(err.Error(), "already running") {
			httputil.Error(w, http.StatusConflict, "conflict", err.Error())
			return
		}
		httputil.Error(w, http.StatusInternalServerError, "internal", "Could not start remediation")
		return
	}
	payload, err := s.payload(job.ID, joinWorkspace(s.workspace, job.ID), mat.HostWorkspace, f, mat.Scanners, userID)
	if err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	if err := s.client.Remediate(r.Context(), payload); err != nil {
		_, _ = s.pool.Exec(r.Context(), `UPDATE agent_jobs SET state='FAILED', error_message=$2, finished_at=now(), updated_at=now() WHERE id=$1`, job.ID, err.Error())
		httputil.Error(w, http.StatusBadGateway, "ai_error", err.Error())
		return
	}
	httputil.JSON(w, http.StatusAccepted, job)
}

func (s *Service) GetJob(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	job, err := s.loadJob(r.Context(), userID, chi.URLParam(r, "jobID"))
	if err != nil {
		writeJobErr(w, err)
		return
	}
	httputil.JSON(w, http.StatusOK, job)
}

func (s *Service) JobEvents(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	job, err := s.loadJob(r.Context(), userID, chi.URLParam(r, "jobID"))
	if err != nil {
		writeJobErr(w, err)
		return
	}
	if r.URL.Query().Get("stream") == "1" || strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		s.streamSSE(w, r, job.ID)
		return
	}
	events, err := s.listEvents(r.Context(), job.ID)
	if err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	httputil.JSON(w, http.StatusOK, map[string]any{"job_id": job.ID, "state": job.State, "events": events})
}

func (s *Service) Patch(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	job, err := s.loadJob(r.Context(), userID, chi.URLParam(r, "jobID"))
	if err != nil {
		writeJobErr(w, err)
		return
	}
	diff, _ := job.Result["diff"].(string)
	if strings.TrimSpace(diff) == "" {
		httputil.Error(w, http.StatusNotFound, "not_found", "No patch is available for this job")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="bugcode-shield-`+job.ID[:8]+`.patch"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(diff))
}

func (s *Service) JobResult(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	job, err := s.loadJob(r.Context(), userID, chi.URLParam(r, "jobID"))
	if err != nil {
		writeJobErr(w, err)
		return
	}
	httputil.JSON(w, http.StatusOK, map[string]any{
		"job_id": job.ID,
		"state":  job.State,
		"result": job.Result,
	})
}

func (s *Service) Cancel(w http.ResponseWriter, r *http.Request) {
	s.transition(w, r, "CANCELLED", true)
}

func (s *Service) Reject(w http.ResponseWriter, r *http.Request) {
	s.transition(w, r, "REJECTED", true)
}

func (s *Service) Status(w http.ResponseWriter, r *http.Request) {
	body, err := s.client.Health(r.Context())
	if err != nil {
		httputil.JSON(w, http.StatusOK, map[string]any{
			"ai_ready": false,
			"provider": "ollama",
			"error":    explainUnavailable(err),
		})
		return
	}
	ready := true
	if ollama, ok := body["ollama"].(map[string]any); ok {
		ready, _ = ollama["ok"].(bool)
	}
	out := map[string]any{"ai_ready": ready, "provider": "ollama", "agent": body}
	if !ready {
		out["error"] = explainUnavailable(fmt.Errorf("%v", body["ollama"]))
	}
	httputil.JSON(w, http.StatusOK, out)
}

func (s *Service) transition(w http.ResponseWriter, r *http.Request, state string, cancelAgent bool) {
	userID := auth.UserID(r.Context())
	job, err := s.loadJob(r.Context(), userID, chi.URLParam(r, "jobID"))
	if err != nil {
		writeJobErr(w, err)
		return
	}
	if _, err := s.orgs.RequireProjectAccess(r.Context(), userID, job.ProjectID, true); err != nil {
		httputil.WriteAppError(w, err)
		return
	}
	if terminal(job.State) && job.State != "AWAITING_APPROVAL" {
		httputil.Error(w, http.StatusConflict, "conflict", "This job is already finished")
		return
	}
	if cancelAgent {
		_ = s.client.Cancel(r.Context(), job.ID)
	}
	_, _ = s.pool.Exec(r.Context(), `UPDATE agent_jobs SET state=$2, finished_at=now(), updated_at=now() WHERE id=$1`, job.ID, state)
	_, _ = s.pool.Exec(r.Context(), `INSERT INTO agent_audit_logs (job_id, user_id, action, detail) VALUES ($1,$2,$3,$4)`, job.ID, userID, strings.ToLower(state), []byte(`{}`))
	if state == "CANCELLED" || state == "REJECTED" {
		s.removeWorkspace(job.ID)
	}
	job, _ = s.loadJob(r.Context(), userID, job.ID)
	httputil.JSON(w, http.StatusOK, job)
}

func (s *Service) streamSSE(w http.ResponseWriter, r *http.Request, jobID string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		httputil.Error(w, http.StatusInternalServerError, "internal", "streaming is not available")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	events, err := s.listEvents(r.Context(), jobID)
	if err == nil {
		for _, ev := range events {
			payload, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", payload)
		}
		flusher.Flush()
	}
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	lastID := int64(0)
	if len(events) > 0 {
		lastID = events[len(events)-1].ID
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			rows, err := s.pool.Query(r.Context(), `
				SELECT id, COALESCE(state,''), level, message, payload, created_at
				FROM agent_job_events WHERE job_id=$1 AND id>$2 ORDER BY id ASC
			`, jobID, lastID)
			if err != nil {
				return
			}
			for rows.Next() {
				var ev JobEvent
				var payload []byte
				if err := rows.Scan(&ev.ID, &ev.State, &ev.Level, &ev.Message, &payload, &ev.CreatedAt); err != nil {
					rows.Close()
					return
				}
				_ = json.Unmarshal(payload, &ev.Payload)
				lastID = ev.ID
				body, _ := json.Marshal(ev)
				fmt.Fprintf(w, "data: %s\n\n", body)
			}
			rows.Close()
			flusher.Flush()
			var state string
			_ = s.pool.QueryRow(context.Background(), `SELECT state FROM agent_jobs WHERE id=$1`, jobID).Scan(&state)
			if terminal(state) && state != "AWAITING_APPROVAL" {
				return
			}
			if state == "AWAITING_APPROVAL" {
				return
			}
		}
	}
}

func writeJobErr(w http.ResponseWriter, err error) {
	if errors.Is(err, httputil.ErrForbidden) || errors.Is(err, httputil.ErrUnauthorized) {
		httputil.WriteAppError(w, err)
		return
	}
	if strings.Contains(err.Error(), "not found") {
		httputil.Error(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	httputil.WriteAppError(w, err)
}

func (s *Service) requireOllama(ctx context.Context) error {
	body, err := s.client.Health(ctx)
	if err != nil {
		return err
	}
	ollama, _ := body["ollama"].(map[string]any)
	if ollama != nil {
		if ok, _ := ollama["ok"].(bool); !ok {
			if msg, _ := ollama["error"].(string); msg != "" {
				return fmt.Errorf("%s", msg)
			}
			return fmt.Errorf("Ollama is not ready")
		}
	}
	return nil
}

func explainUnavailable(err error) string {
	msg := err.Error()
	if strings.Contains(strings.ToLower(msg), "not installed") {
		return msg
	}
	return "Local Ollama / Mistral is not reachable. Start Ollama, run `ollama pull mistral`, and retry. " + msg
}

func joinWorkspace(root, jobID string) string {
	return strings.TrimRight(root, "/") + "/" + jobID + "/workspace"
}
