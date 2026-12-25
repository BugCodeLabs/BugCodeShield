---
title: "How to Scan a Codebase and Solve Findings with a Local AI Agent"
slug: "scan-code-with-local-ai-agent"
tags: security, docker, ai, go
seoTitle: "How to Scan a Codebase and Solve Findings with a Local AI Agent"
seoDescription: "Scan a project with Semgrep, Trivy, and Gitleaks, then use a local Mistral agent to explain each issue and suggest a fix on your own machine."
---

<!--
This file is the draft you paste into Hashnode. freeCodeCamp's Hashnode guide
(https://www.freecodecamp.org/news/freecodecamp-hashnode-publication-guide/)
requires the steps below. Do not publish this comment.

Before you write:
1. Create a free account at hashnode.com.
2. Email your Hashnode username to editorial@freecodecamp.org and wait for the publication invite.
3. Rewrite this draft in your own words and run every command. They do not accept unchanged AI text.

In the editor:
1. Click Write. Paste this file in from here so links, tables, and code blocks convert to rich text.
   Do not retype links or images as markdown inside Hashnode. Those stay as raw text.
2. Put the title in the title field. Leave the subtitle empty. freeCodeCamp does not use subtitles.
3. Do not upload a cover. Email a photo of yourself to editorial@freecodecamp.org only if you want it on the cover. Their designer makes the cover. No generated images.
4. Click Publish. Under "Select a blog", choose the freeCodeCamp publication.
5. Set the slug to scan-code-with-local-ai-agent. Keep it short and clear.
6. Add 3 to 5 tags, in this order: security, docker, ai, go. Do not add a MathJax tag. This article has no equations.
7. Replace the table of contents after you can preview. Hashnode's own table-of-contents button does not work for this publication.
   Open the three-dot menu, choose See preview, and copy that preview URL.
   Paste it into https://toc-generator.ashutoshkrris.in/freecodecamp and choose the H2 plus H3 table.
   Replace the list below with the generated list.
8. Where a comment names a screenshot, drag the image into that spot, or type / and choose Image.
   Click the image, click the T button, and paste the alt text from the comment. There is no caption field. Keep each file under 1 MB.
9. Read the preview and confirm code blocks, tables, and links rendered.
10. Click Submit Article. Then email the draft URL, not the preview URL, to editorial@freecodecamp.org.
    Both steps are required.
-->

One scanner report is a partial view of a project. [Semgrep](https://semgrep.dev/) can flag dangerous code, and [Trivy](https://trivy.dev/) can flag vulnerable dependencies and misconfigured files. [Gitleaks](https://github.com/gitleaks/gitleaks) can flag secrets that should never have been committed. You can run all three and still end up with three files that do not share a layout.

In this tutorial you will scan one project on your own machine, read the issues in one dashboard, and then hand a single issue to a local agent. The agent inspects a copy of the file, explains the finding, and returns a suggested edit. The model is Mistral through [Ollama](https://ollama.com/) on your computer, so that step does not send the source to a paid API.

The working example is BugCode Shield, an open source local web app under the Apache License 2.0. Docker starts the scanners and removes them when they exit. You can follow the scan and the agent on one computer.

Here is what this tutorial covers:

- [How to Prepare Before the First Scan](#heading-how-to-prepare-before-the-first-scan)
- [What Semgrep, Trivy, and Gitleaks Each Check](#heading-what-semgrep-trivy-and-gitleaks-each-check)
- [How to Start the Local Stack](#heading-how-to-start-the-local-stack)
  - [How to Clone the Repository and Start the App](#heading-how-to-clone-the-repository-and-start-the-app)
  - [How to Check That the Services Are Up](#heading-how-to-check-that-the-services-are-up)
- [How to Scan the Sample Project](#heading-how-to-scan-the-sample-project)
  - [How to Register and Attach the Sample Folder](#heading-how-to-register-and-attach-the-sample-folder)
  - [How to Watch the Scan Finish](#heading-how-to-watch-the-scan-finish)
  - [How to Use a ZIP or a GitHub Repository](#heading-how-to-use-a-zip-or-a-github-repository)
- [How to Follow a Scan Through the System](#heading-how-to-follow-a-scan-through-the-system)
- [How to Keep Scanner Containers Isolated](#heading-how-to-keep-scanner-containers-isolated)
  - [How to Read the Docker Run Flags](#heading-how-to-read-the-docker-run-flags)
- [How to Read the Finding List](#heading-how-to-read-the-finding-list)
- [How to Export the Scan Report](#heading-how-to-export-the-scan-report)
- [How to Solve an Issue with the Local Agent](#heading-how-to-solve-an-issue-with-the-local-agent)
  - [How to Start the Local Model](#heading-how-to-start-the-local-model)
  - [How to Ask the Agent for a Fix](#heading-how-to-ask-the-agent-for-a-fix)
  - [How the Agent Works Through the Issue](#heading-how-the-agent-works-through-the-issue)
- [How to Contribute a First Change](#heading-how-to-contribute-a-first-change)
- [How to Judge a Scan Result](#heading-how-to-judge-a-scan-result)
- [Conclusion](#heading-conclusion)

## How to Prepare Before the First Scan

You should be comfortable with the command line and with the idea of a container. You can follow the scan and the agent without writing Go or Next.js. You will want that background later, if you change the code.

Complete these steps before you clone anything:

1. Install [Docker Engine](https://docs.docker.com/engine/install/) and Docker Compose version 2. Run `docker compose version` and confirm it prints a version.
2. Install Git. You will use it to clone the project.
3. Install [Ollama](https://ollama.com/) and start it. This is the local model server. The agent calls `mistral:latest` on this machine, which keeps the issue text off a paid API. If you already have that model, leave it. If you cannot install Ollama on the host, the later section "How to Start the Local Model" starts a copy inside Docker.
4. Open a current browser. The dashboard and the agent both run there.
5. Free several gigabytes of disk. The first setup pulls Postgres, Redis, RabbitMQ, MinIO, the web app, the API (Application Programming Interface), the worker, the scanner images, and the agent. The Mistral model needs more space on top of that.

SonarQube and OWASP Dependency-Check are optional here. OWASP is the Open Worldwide Application Security Project. Leave both tools off for the first scan. SonarQube needs several gigabytes of memory, and the first boot can take a few minutes.

## What Semgrep, Trivy, and Gitleaks Each Check

These tools overlap on purpose, and that overlap helps. A secret in a source file and the same secret in Git history are both problems. Two tools may describe them in different words.

| Tool | Kind of check | What you are looking for |
| --- | --- | --- |
| Semgrep | Static application security testing | Dangerous patterns in source, such as passing request data into `eval` |
| Trivy | Dependencies, misconfiguration, and some secrets | Known vulnerabilities, called Common Vulnerabilities and Exposures, and risky config files |
| Gitleaks | Secret detection | API keys, tokens, and similar strings in files and Git history |

The repository includes a sample that is unsafe on purpose. It is a small [Express](https://expressjs.com/) app with a hardcoded key and a request value passed into `eval`. Keep it as a fixture. The file is [`testdata/vulnerable-sample/app.js`](https://github.com/BugCodeLabs/BugCodeShield/blob/main/testdata/vulnerable-sample/app.js).

```javascript
// testdata/vulnerable-sample/app.js
// Intentionally unsafe sample for scanner tests. Do not deploy.
const stripeKey = "sk_live_51ExampleExampleExampleExampleExample0001";

app.get("/search", (req, res) => {
  const q = req.query.q;
  eval("result = " + q);
  res.send(String(result));
});
```

Semgrep has a reason to flag the `eval` call. Gitleaks has a reason to flag the key string. Trivy has a dependency lockfile to inspect. After the scan you can read those results on one page.

## How to Start the Local Stack

### How to Clone the Repository and Start the App

Clone the repository and run setup from the project root:

```bash
git clone https://github.com/BugCodeLabs/BugCodeShield.git
cd BugCodeShield
./scripts/setup.sh
./scripts/start.sh
```

`setup.sh` checks that Docker and Compose are installed. If `.env` does not exist, the script copies `.env.example` and replaces the placeholder passwords with random values from `openssl rand`. It also creates `data/scans`, `data/cache`, and `data/sources`, then builds the app images and pulls the scanner images.

The pinned scanner images at the time of writing are:

- `semgrep/semgrep:1.97.0`
- `aquasec/trivy:0.58.1`
- `zricethezav/gitleaks:v8.21.2`

`start.sh` brings the Compose stack up.

### How to Check That the Services Are Up

When the stack is ready, open [http://localhost:3000](http://localhost:3000).

<!-- Image: drag your home-page screenshot here. Click the image, click T, and set this alt text:
BugCode Shield home page in the browser at localhost port 3000, with a way to create an account.
-->

These are the services you will use:

| Service | Address | What it is for |
| --- | --- | --- |
| Web | http://localhost:3000 | The dashboard you click through |
| API health | http://localhost:3001/health/ready | A quick check that the API can reach its dependencies |
| RabbitMQ management | http://localhost:15672 | The queue that holds scan jobs |
| MinIO console | http://localhost:9001 | Object storage for uploaded ZIP files |
| SonarQube | http://localhost:9002 | Optional. Leave it alone on the first scan |

Operator passwords live only in your local `.env`. That file is not part of the repository. Compose publishes these ports on `127.0.0.1`, so other machines on your network cannot reach them.

If the page does not load, run `docker compose ps` and `docker compose logs -f api worker`. The API is ready when [http://localhost:3001/health/ready](http://localhost:3001/health/ready) returns success.

## How to Scan the Sample Project

### How to Register and Attach the Sample Folder

Create an account in the browser, then point a project at the sample.

1. Open [http://localhost:3000/register](http://localhost:3000/register). Enter your name, email, and a password of at least 8 characters. Registration also creates a default organization, and you land on Projects.
2. Choose "New project". A project is only a name until you attach source. Open the project card.
3. Under "Add source code", choose "Scan a folder on this computer". Pick `testdata/vulnerable-sample` inside the clone, or paste its full path. The folder must sit under your home directory. The app leaves that tree on disk. The scanner container mounts the path read-only.
4. Leave Semgrep, Trivy, and Gitleaks selected. Leave SonarQube and Dependency-Check off.
5. Choose "Start scan".

<!-- Image: drag your project-page screenshot here. Click the image, click T, and set this alt text:
Project page with the vulnerable sample folder selected and Semgrep, Trivy, and Gitleaks checked.
-->

### How to Watch the Scan Finish

The scan page moves the status from `QUEUED` to `PREPARING` to `RUNNING`. Each tool moves from waiting, to running, to done. A live log streams over a WebSocket while the worker writes lines.

The page keeps issues hidden until every selected tool has finished. When the status is `COMPLETED`, the page switches to Issues.

<!-- Image: drag your scan-page screenshot here. Click the image, click T, and set this alt text:
Scan page showing status COMPLETED and live log lines from Semgrep, Trivy, and Gitleaks.
-->

You should see groups such as vulnerability and secret leak, with a file path, a line, and a snippet. A count of zero means the attached folder was empty or unrelated. Start a new scan against `testdata/vulnerable-sample`.

### How to Use a ZIP or a GitHub Repository

A folder on the same computer is the usual path. Two other source types are available when you need them.

- ZIP. MinIO stores the archive, and the worker extracts it on disk before the scanners run.
- GitHub. Public repositories need no token. For a private repository, save a GitHub personal access token under Settings. The worker uses that token only for `git clone`. The worker does not pass the token into the scanner environment.

## How to Follow a Scan Through the System

The browser does not talk to Postgres, RabbitMQ, Redis, or MinIO. Next.js on port 3000 proxies API calls. The scan socket connects to the API on port 3001, because the browser cannot set an `Authorization` header on a WebSocket. Login returns a JSON Web Token, and the page sends that same token as a query parameter on the socket.

This is the path of one scan:

1. The API records the source and inserts a scan row.
2. The API publishes a job to the RabbitMQ queue `bugcodeshield.scans`.
3. The Go worker consumes the job and prepares an isolated workspace.
4. The worker calls `docker run` once per scanner. Semgrep, Trivy, and Gitleaks run at the same time, each with its own output directory.
5. The worker reads each JSON report, maps it into one finding shape, and stores the rows in Postgres.
6. Redis publishes live events. The API forwards those events to your open scan page.

One scanner can fail while the others still finish. A missing Trivy database download leaves a finished Semgrep report in place.

The code layout matches that split. `cmd/api` is the HTTP process. `cmd/worker` is the process that consumes the queue and starts containers. Shared rules live under `internal/`, including `internal/scanning` for the Docker invocation and `internal/source` for ZIP, folder, and GitHub inputs. The Next.js user interface lives in `apps/web`.

## How to Keep Scanner Containers Isolated

You are pointing automated tools at project files you did not audit. Those files can contain hostile build scripts, odd symlinks, or secrets. The worker treats the source as untrusted.

Only the worker mounts the host Docker socket, because some process has to call `docker run`. The scanner containers do not receive that socket. They also have no route to Postgres, Redis, or MinIO. They join a dedicated `scanners` network so they can download rules and vulnerability data, and they stay off the application network.

### How to Read the Docker Run Flags

For Semgrep, the worker builds a command like the one below. The job supplies the paths and the scan identifier. The image arguments are the real Semgrep flags from `internal/scanning/runner.go`, shortened here to the first configs.

This is the worker's command. You do not type it yourself.

```bash
docker run --rm \
  --name bugcodeshield-semgrep-abc12345 \
  --memory 1536m \
  --cpus 1 \
  --pids-limit 256 \
  --tmpfs /tmp:rw,exec,nosuid,size=2g \
  --cap-drop ALL \
  --security-opt no-new-privileges \
  --network bugcode-shield_scanners \
  -v /absolute/path/to/project:/src:ro \
  -v /absolute/path/to/out:/out \
  semgrep/semgrep:1.97.0 \
  semgrep scan \
  --metrics off \
  --config p/default \
  --config p/security-audit \
  --json --output /out/semgrep.json /src
```

Each flag has a job:

- `--rm` deletes the container when the process exits, so the next scan starts clean.
- `--memory`, `--cpus`, and `--pids-limit` keep one scanner from taking the whole machine.
- `--tmpfs` gives the tool a writable temporary directory and leaves your source mount untouched.
- `--cap-drop ALL` removes Linux capabilities such as changing file ownership or loading kernel modules.
- `no-new-privileges` stops a process inside the container from gaining extra privileges through a setuid binary.
- `/src` is mounted read-only. The tool can read the project. It cannot edit it.
- `/out` is the writable path for the report. After the container exits, the worker reads `semgrep.json`, `trivy.json`, or `gitleaks.json` from that directory.

The worker skips generated directories for every language it scans, not only JavaScript. The list in `internal/source/skip.go` includes `node_modules`, `vendor`, `target`, `.venv`, `dist`, `.git`, `.next`, and coverage folders. The tools then stay on the code you wrote.

The worker redacts Gitleaks output before the dashboard renders it. A finding can tell you that a secret exists, and where, while the full secret stays off the page.

## How to Read the Finding List

Semgrep, Trivy, and Gitleaks write different JSON. The worker parses each report and inserts rows in one finding model. Every finding has a category:

- `security_hotspot`
- `vulnerability`
- `infrastructure`
- `secret_leak`
- `duplication`
- `code_quality`

On the issues page you can filter by those groups, by severity from critical down to informational, by scanner, and by file. Open one issue and the page shows the category, the scanner that reported it, the file, the line, a snippet, and the remediation text from the tool.

<!-- Image: drag your finding screenshot here. Click the image, click T, and set this alt text:
Issue detail for the sample project, with the scanner name, file path, line number, and code snippet visible.
-->

Two tools can describe one problem in two rows. The page still shows which engine made each claim, which is easier to triage than three files in a temporary directory.

## How to Export the Scan Report

From the issues view, choose JSON when you want the dashboard payload. Choose SARIF when another tool expects the Static Analysis Results Interchange Format. [SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-v2.1.0.html) is the format many editors and code hosts already render. You can archive either file with the scan, then diff it after you change the sample and scan again.

<!-- Image: drag your export screenshot here. Click the image, click T, and set this alt text:
Issues view with JSON and SARIF export controls for the completed sample scan.
-->

The project danger zone asks you to type the project name before it deletes anything. That action removes the project's scans, findings, logs, and any stored ZIP copy. The original folder on disk stays where it is.

## How to Solve an Issue with the Local Agent

A scanner row tells you something looks wrong. The local agent is how you work that one issue. It runs on a copy of the file, asks Mistral what to inspect, and stops with an explanation plus a replacement you can copy. Your project files stay where they are until you edit them yourself.

### How to Start the Local Model

Use the Ollama you already installed when it is running and `mistral:latest` is present. The start script pulls that model only when it is missing. It does not download the model again if it is already on the machine.

If `ollama list` fails because Ollama is not installed, start the embedded server from the project root:

```bash
docker compose --profile embedded-ollama up -d
```

Open Settings from the profile menu if the issue page says the model is unreachable. You can set the Ollama address and the model name there. The default model is `mistral:latest`, and the agent calls it at temperature 0.

### How to Ask the Agent for a Fix

1. Finish the sample scan and open one issue, such as the `eval` finding or the hardcoded key.
2. Choose "Suggest a solution". The button label changes to "Finding the exact line…" while the job runs.
3. Read the one-line explanation, then the suggested edit. The card shows the file, the line, the old lines, and the replacement.
4. Choose "Copy code" when you want only the new lines. Choose "Copy diff" when you want the file, the line, and both sides of the change.
5. If the edit is wrong, use "Chat to revalidate". Say why, or paste a better line, and choose "Send". The same local model revises that issue. It still does not write the original file.
6. Apply the copy in your editor, then run the scan again and confirm that issue is gone.

<!-- Image: drag your agent screenshot here. Click the image, click T, and set this alt text:
Issue page showing a local Mistral suggestion, with the original line, the replacement, and Chat to revalidate.
-->

### How the Agent Works Through the Issue

The dashboard does not call Mistral directly. Next.js calls the Go API. The API copies the reported file into `data/agent/<jobId>/workspace` and asks the agent service to run.

That service is a [LangGraph](https://langchain-ai.github.io/langgraph/) loop backed by Ollama. Mistral often has no reliable built-in tool call, so the loop asks for one JSON object at a time. A tool step looks like `{"tool":"read_file","input":{...}}`. A finished step looks like `{"done":true,"explanation":"...","suggested":"..."}`. Invalid JSON is sent back into the loop as an error, and the model tries again.

On "Suggest a solution" the loop is read-only and short, at most a few steps. It may list files, read the reported file, search the copy, or inspect a dependency manifest. It may not patch, build, or scan during that pass. When it has a replacement for the reported lines, it returns that text to the page.

"Chat to revalidate" continues on the same issue and the same model. Your message and the previous suggestion go back into the loop. The revised lines replace the card. The original folder you scanned is still untouched.

A longer job, remediate, uses the same local model on the same kind of copy. It analyzes the finding, writes a plan, applies a patch inside the copy, runs an allowlisted check, and scans that copy again. The sandbox for those tools has no network, drops all capabilities, and does not receive the Docker socket. That job also leaves your real project files unchanged. You still copy a result you agree with.

Each issue stays on your machine. Ollama serves `mistral:latest` locally, and the stack does not require an OpenAI key for this path. That is the cost cut: you pay in disk and CPU for the model, not per token to a hosted API.

## How to Contribute a First Change

The project accepts contributions from people who have run it. You can try the sample before you propose a change, and a first pull request can be small.

1. Start. Use the clone and start commands above, register, and scan `testdata/vulnerable-sample`. Read `CONTRIBUTING.md` and `docs/README.md`.
2. Review. Compare the screen with `docs/user-guide.md`. On a pull request, check that the description says why, that `.env` is absent, and that scanner containers do not receive the Docker socket.
3. Ask. Open a GitHub issue for a bug or a question. Say what you clicked, what you expected, and paste `docker compose ps`. Report a security bug through the private advisory steps in `SECURITY.md`.

A useful first change is a documentation fix, a clearer empty state, or a test around an existing parser. Keep the pull request to one concern. Contributions use the Apache License 2.0, and the code of conduct applies to issues and reviews.

## How to Judge a Scan Result

Read the finding before you treat it as a defect. These tools miss bugs that appear only when the program runs, and they also report patterns that are harmless in context.

The stack stays inside a fixed boundary. Your dependencies, tests, and application remain files on the host, and the scan does not launch them. A model suggestion stays as text you copy. A folder scan leaves the tree on disk, and MinIO stores an object when you upload a ZIP.

If you later enable SonarQube, plan for a heavier scanner container, about 5 GB, and a server that can take several minutes to report `UP`. When that scanner is still booting, Semgrep, Trivy, and Gitleaks can still finish.

## Conclusion

You ran Semgrep, Trivy, and Gitleaks against one project, then used a local Mistral agent on a single issue. The agent worked a copy of the file in a loop, explained the finding, and gave you a suggestion to copy. The scanners stayed in locked-down containers, and the model stayed on your machine.

Run the same three tools against a real project folder next. Open one real issue, ask the local agent for a suggestion, and apply only the edit you have checked. Scan again so the dashboard shows the difference.

If you want to help the project, start with the sample scan, review the screen against the user guide, and ask in an issue when something does not match: [github.com/BugCodeLabs/BugCodeShield](https://github.com/BugCodeLabs/BugCodeShield).
