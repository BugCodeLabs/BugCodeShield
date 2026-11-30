# BugCode Shield

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![CI](https://github.com/BugCodeLabs/BugCodeShield/actions/workflows/ci.yml/badge.svg)](https://github.com/BugCodeLabs/BugCodeShield/actions/workflows/ci.yml)

Open-source unified code security and quality analysis platform.

Register an account, create a project, upload source (ZIP, folder, or GitHub), and run Semgrep, Trivy, Gitleaks, and optionally SonarQube and OWASP Dependency-Check. Findings land in one dashboard with JSON/SARIF export and an optional AI explanation.

**License:** [Apache License 2.0](LICENSE) · **Contribute:** [CONTRIBUTING.md](CONTRIBUTING.md) · **Security:** [SECURITY.md](SECURITY.md)

## Quick start

```bash
./scripts/setup.sh
./scripts/start.sh
```

Open http://localhost:3000, create an account, then scan `testdata/vulnerable-sample` as a ZIP or folder.

New users: [How to scan your project](http://localhost:3000/guide) · [docs/user-guide.md](docs/user-guide.md)

## Services

| Service | URL |
| --- | --- |
| Web | http://localhost:3000 |
| API ready | http://localhost:3001/health/ready |
| RabbitMQ | http://localhost:15672 |
| MinIO | http://localhost:9001 |
| SonarQube | http://localhost:9002 |

Credentials for operator UIs are in `.env`.

```bash
docker compose up -d
docker compose ps
docker compose logs -f worker
docker compose down          # keep data
docker compose down -v       # DELETE data
```

## Scan flow

1. API stores source in MinIO and enqueues a RabbitMQ job.
2. The worker prepares an isolated workspace.
3. Scanners run in separate Docker containers: no privileges, dropped capabilities, read-only source, no access to Postgres/Redis/MinIO.
4. Reports are normalized into a common finding model.

The worker mounts the host Docker socket. Scanner containers never receive that socket.

Ask AI suggests a fix using the Ollama already on this PC. `mistral:latest` is pulled only if it is missing. It does not change your files. See [`docs/agent.md`](docs/agent.md).

## Documentation

New contributors: start at [`docs/README.md`](docs/README.md) (architecture, requirements, data flow, contributing). End users: [`docs/user-guide.md`](docs/user-guide.md).

## License

Copyright 2026 BugCode Labs and contributors. Licensed under the [Apache License, Version 2.0](LICENSE).

You may use, modify, and distribute this software under those terms. Scanner images pulled at runtime (Semgrep, Trivy, Gitleaks, SonarQube, Dependency-Check) keep their own licenses; see [NOTICE](NOTICE).
