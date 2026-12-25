# BugCode Shield

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![CI](https://github.com/BugCodeLabs/BugCodeShield/actions/workflows/ci.yml/badge.svg)](https://github.com/BugCodeLabs/BugCodeShield/actions/workflows/ci.yml)

Open-source unified code security and quality analysis platform.

Register an account, create a project, upload source (ZIP, folder, or GitHub), and run Semgrep, Trivy, Gitleaks, and optionally SonarQube and OWASP Dependency-Check. Findings land in one dashboard with JSON/SARIF export and an optional AI explanation.

**License:** [Apache License 2.0](LICENSE) · **Contribute:** [CONTRIBUTING.md](CONTRIBUTING.md) · **Security:** [SECURITY.md](SECURITY.md)

## Quick start

You need [Docker Engine](https://docs.docker.com/engine/install/) and Docker Compose v2 (`docker compose version`).

```bash
git clone https://github.com/BugCodeLabs/BugCodeShield.git
cd BugCodeShield
./scripts/setup.sh
./scripts/start.sh
```

Open http://localhost:3000, create an account, then scan `testdata/vulnerable-sample` as a ZIP or folder.

New users: [How to scan your project](http://localhost:3000/guide) · [docs/user-guide.md](docs/user-guide.md)

`setup.sh` creates `.env` from `.env.example` and fills passwords when `.env` is missing. It does not overwrite an existing `.env`.

## Join the project

You can run the app, review a change, or ask a question. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md) before you open a pull request. Your contribution is licensed under Apache 2.0.

### Start

1. Clone the repository and run the quick start above.
2. Register at http://localhost:3000 and scan `testdata/vulnerable-sample`. That folder is a fixture. Do not deploy it.
3. Read [docs/README.md](docs/README.md), then [development setup](docs/development-setup.md) if you want to change the Go API, the worker, or the Next.js app.
4. Branch from the default branch. Use a name that matches the change, such as `fix/trivy-skip-dirs` or `docs/user-guide`.

A good first change is small: one doc fix, one UI bug, or one parser test. Say why in the pull request, how you tested it, and whether it touches Docker, migrations, or secrets. Do not commit `.env`, tokens, or files under `data/`.

### Review

Before you review someone else's pull request, run the sample scan yourself so you know what a healthy result looks like.

On the pull request, check:

- The description says why the change exists and how to test it.
- Scanner containers still have no Docker socket, and untrusted project code still does not run on the host. See [requirements](docs/requirements-overview.md).
- Ports stay on `127.0.0.1`. Secrets are not logged, and `.env` is not in the diff.
- UI changes were clicked through in the browser, not only described.

Leave comments on the lines that need a change. If the scan path is unclear, ask the author to paste the worker log.

### Ask

- Questions, bugs, and ideas: [open a GitHub issue](https://github.com/BugCodeLabs/BugCodeShield/issues/new). Include what you clicked, what you expected, and the output of `docker compose ps`.
- Security bugs (token theft, another user's source, a scanner escaping its container): follow [SECURITY.md](SECURITY.md). Do not open a public issue for those.
- Day-to-day behavior questions: [user guide](docs/user-guide.md) for using the app, [architecture](docs/architecture.md) for where the code lives.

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
