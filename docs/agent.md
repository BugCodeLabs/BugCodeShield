# Ask AI

BugCode Shield keeps the Go API as the public surface. LangGraph.js runs in the `agent` sidecar. Ollama serves `mistral:latest` locally. No paid API key is required.

## Architecture

```text
Browser  →  Next.js  →  Go API  →  agent (LangGraph)
                                  →  Ollama (Mistral)
                                  →  isolated Docker workspace
Go API  ←  Redis pub/sub events  ←  agent
```

The original repository is copied into `data/agent/<jobId>/workspace`. Tools never receive a shell or the Docker socket. The agent process (trusted) starts sandbox containers the same way the scan worker starts scanner containers.

## Workflow

**Suggest a solution** (`POST /api/v1/findings/{id}/explain`) is a read-only pass. It inspects a copy of the reported file or dependency manifest and returns a short explanation plus a concrete suggested fix.

**Chat to revalidate** (`POST /api/v1/findings/{id}/chat`) continues on the same issue with the same local model. You can say the edit is wrong and paste a correct line; the suggestion is revised. It still does not change your files.

## Ollama

```bash
./scripts/start.sh
# If this PC already has Ollama + mistral, the model is not downloaded again.
# If Ollama is running but mistral is missing, it pulls once.
# If Ollama is not installed, Compose starts an embedded server:
# docker compose --profile embedded-ollama up -d
```

Mistral often lacks reliable native tool calling. The agent always uses validated JSON actions (`{"tool":"...","input":{...}}` or `{"done":true,...}`).

Defaults: temperature 0, 3 LLM retries, 20 agent steps.

## Local development

```bash
cd apps/agent && npm install && npm test
export AGENT_TOKEN="$(sed -n 's/^AGENT_TOKEN=//p' ../../.env)" REDIS_PASSWORD="$(sed -n 's/^REDIS_PASSWORD=//p' ../../.env)"
OLLAMA_BASE_URL=http://127.0.0.1:11434 npm run dev
```

Go unit tests: `go test ./internal/agent/`.

## Security restrictions

- Path traversal and symlink escapes rejected
- Every route except `/health` requires `AGENT_TOKEN`
- Build and test sandbox: `--network none`, `--cap-drop ALL`, no Docker socket, uid 65532
- Allowlisted build/test/scanner commands only
- One active remediation job per finding
- Audit rows in `agent_audit_logs`
- Secrets are not logged

## Troubleshooting

| Symptom | Check |
| --- | --- |
| `ai_disabled` | `curl http://127.0.0.1:8088/health` and `ollama list` |
| Model missing | `./scripts/ensure-ollama-model.sh` (pulls only if `mistral:latest` is not already installed) |
| `unauthorized` | `AGENT_TOKEN` differs between the API and the agent. Run `./scripts/setup.sh`, then `./scripts/start.sh` |
| Agent unhealthy | `docker compose logs agent` — Redis password, Docker socket |
