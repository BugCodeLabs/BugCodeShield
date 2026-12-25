package agent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"syscall"

	"bugcode-shield/internal/auth"
	"bugcode-shield/internal/httputil"

	"github.com/go-chi/chi/v5"
)

func (s *Service) Approve(w http.ResponseWriter, r *http.Request) {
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
	if job.State != "AWAITING_APPROVAL" {
		httputil.Error(w, http.StatusConflict, "conflict", "Only a verified solution waiting for approval can be applied")
		return
	}
	var originKind, originPath, originRev string
	if err := s.pool.QueryRow(r.Context(), `
		SELECT COALESCE(origin_kind,''), COALESCE(origin_path,''), COALESCE(origin_revision,'')
		FROM agent_jobs WHERE id=$1
	`, job.ID).Scan(&originKind, &originPath, &originRev); err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	diff, _ := job.Result["diff"].(string)
	if strings.TrimSpace(diff) == "" {
		httputil.Error(w, http.StatusConflict, "conflict", "This job has no patch to apply")
		return
	}

	applied := false
	if originKind == "local" && originPath != "" {
		root := s.paths.ToView(originPath)
		if current := SourceRevision(root); current == "" || current != originRev {
			httputil.Error(w, http.StatusConflict, "conflict", "The original folder changed since the agent copied it. Reject this job and run Generate Verified Solution again.")
			return
		}
		if err := applyUnifiedDiff(root, diff); err != nil {
			if errors.Is(err, syscall.EROFS) || errors.Is(err, fs.ErrPermission) {
				httputil.Error(w, http.StatusConflict, "conflict", "The API can only read this folder, so nothing was changed. Download the patch and apply it with `git apply`.")
				return
			}
			httputil.Error(w, http.StatusConflict, "conflict", "Could not apply the approved patch: "+err.Error())
			return
		}
		applied = true
	}

	raw, _ := json.Marshal(job.Result)
	_, _ = s.pool.Exec(r.Context(), `UPDATE agent_jobs SET state='COMPLETED', finished_at=now(), updated_at=now(), result=$2 WHERE id=$1`, job.ID, raw)
	s.removeWorkspace(job.ID)
	detail, _ := json.Marshal(map[string]any{"applied_to_origin": applied, "origin_kind": originKind})
	_, _ = s.pool.Exec(r.Context(), `INSERT INTO agent_audit_logs (job_id, user_id, action, detail) VALUES ($1,$2,'approve',$3)`, job.ID, userID, detail)
	job, _ = s.loadJob(r.Context(), userID, job.ID)
	httputil.JSON(w, http.StatusOK, map[string]any{
		"job":               job,
		"applied_to_origin": applied,
		"message":           applyMessage(applied, originKind),
	})
}

func applyMessage(applied bool, kind string) string {
	if applied {
		return "Approved changes were applied to the original local folder."
	}
	if kind == "" {
		kind = "uploaded"
	}
	return "Patch accepted. The original " + kind + " source was not modified; download the patch to apply it yourself."
}
