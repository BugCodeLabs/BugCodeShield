# Database design

PostgreSQL is the system of record. Migrations live in `internal/db/migrations` and run on API/worker startup.

Core tables:

- `users` — accounts with bcrypt password hashes
- `organizations` / `organization_members` — tenants and RBAC (`owner`, `admin`, `member`, `viewer`)
- `projects` — belong to an organization
- `project_sources` — ZIP / files / GitHub / local; `local_path` for in-place scans; GitHub tokens as AES-GCM ciphertext
- `scans` — lifecycle `QUEUED` → `PREPARING` → `RUNNING` → `COMPLETED` / `FAILED` / `CANCELLED`
- `findings` — normalized scanner results, unique per `(scan_id, fingerprint)`; `category` groups hotspot / vulnerability / infrastructure / secret leak / duplication / code quality
- `scan_logs` — operator-visible progress
- `user_settings` — encrypted GitHub token, optional OpenAI key, Ollama URL/model, `ai_provider`
- `agent_jobs` / `agent_job_events` / `agent_audit_logs` — remediation state machine, logs, approvals

Migrations: `001_init.sql` through `006_agent_jobs.sql`. Applied automatically on API and worker startup. Deleting a project removes its sources, scans, findings, and logs.
