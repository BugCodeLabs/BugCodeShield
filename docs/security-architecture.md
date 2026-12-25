# Security architecture

## Controls

- Secrets come from `.env`. `.env` is gitignored. `.env.example` has placeholders only.
- `setup.sh` generates random passwords when creating `.env`. It also replaces `JWT_SECRET`, `ENCRYPTION_KEY`, and `AGENT_TOKEN` in an existing `.env` if they are missing or still the public example values. The API and worker refuse to start with those values.
- Login allows 10 attempts per email in 15 minutes, then answers `429`. Registration is limited too.
- The agent holds the Docker socket, so every route except `/health` needs `AGENT_TOKEN`, and a job may only use its own folder under `data/agent`. The agent is not on the `scanners` network.
- The git baseline the agent compares against is stored outside the folder the sandbox can write to, so sandboxed code cannot plant git configuration.
- GitHub tokens are passed to `git` through its environment, not the URL. `.git` is removed after cloning and symlinks are checked out as plain files.
- Credential folders in the home directory (`.ssh`, `.aws`, `.config`, and similar) and the home directory itself cannot be chosen as a source.
- Model URLs in Settings cannot point at internal Compose services or link-local addresses.
- Compose publishes ports on `127.0.0.1` only. `ollama-gateway` listens on the Docker bridge address (`DOCKER_BRIDGE_IP`, normally `172.17.0.1`), not on the LAN.
- `web` is on the `frontend` network. Data stores are on `backend` only. `api` spans both.
- Health JSON never includes connection strings or raw infrastructure errors.
- The **worker** mounts the host Docker socket so it can `docker run` scanners. **Scanner containers never receive that socket.**
- The web container runs as non-root. The Compose file runs `api` as root so it can read project folders through a read-only mount of the home directory. The worker and agent must talk to Docker.
- GitHub and optional OpenAI tokens in Settings are AES-GCM ciphertext. The UI only shows a hint (`••••abcd`).
- The AI agent copies source into an isolated workspace. Sandbox containers have no Docker socket, no network, dropped capabilities, and allowlisted commands only. Original repositories change only after Approve plus a revision check, and only when the API can write to the folder. In Compose the home directory is read-only, so download the patch instead.
- Secret values in Gitleaks, Trivy, and Semgrep findings are masked before they are stored.
- Scanner logs are sanitized before they are stored for the dashboard.
- Scan WebSocket auth uses `?token=` (browsers cannot set `Authorization` on `WebSocket`). The HTTP request logger records `path`, not the query string. Do not log `RawQuery` for that route.

## Risks deferred to later phases

| Risk | Phase | Planned control |
| --- | --- | --- |
| Untrusted code execution | 4 | Never run uploads on the host |
| Docker socket in scanners | 4 | No socket in untrusted containers |
| Tenant source leakage | 2–4 | Authz + isolated object keys |
| Login token in `localStorage` | later | HttpOnly cookie. A Content-Security-Policy limits the exposure for now |
| Resource exhaustion | 3–4 | Size limits, timeouts, cgroup caps |

## Credentials in operator UIs

RabbitMQ, MinIO, and SonarQube consoles use the values in `.env`. Do not commit that file. Rotate local passwords by editing `.env` and recreating containers (`docker compose up -d --force-recreate rabbitmq minio`). Changing `SONARQUBE_ADMIN_PASSWORD` after the first start does not reset an existing SonarQube volume; remove `sonarqube_data` only if you intend to wipe that engine.
