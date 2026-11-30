import { spawn } from "node:child_process";
import type { AgentConfig } from "./config.js";

export type ExecResult = {
  ok: boolean;
  code: number;
  stdout: string;
  stderr: string;
  timed_out: boolean;
};

const ALLOWED_BUILD: Record<string, string[]> = {
  go: ["go", "build", "./..."],
  node_build: ["npm", "run", "build"],
  python: ["python3", "-m", "compileall", "-q", "."],
};

const ALLOWED_TEST: Record<string, string[]> = {
  go: ["go", "test", "./..."],
  node_test: ["npm", "test", "--ignore-scripts"],
  pytest: ["python3", "-m", "pytest", "-q"],
};

export function detectCommands(files: string[]): { build?: string[]; test?: string[] } {
  const set = new Set(files);
  const out: { build?: string[]; test?: string[] } = {};
  if (set.has("go.mod")) {
    out.build = ALLOWED_BUILD.go;
    out.test = ALLOWED_TEST.go;
  } else if (set.has("package.json")) {
    out.build = ALLOWED_BUILD.node_build;
    out.test = ALLOWED_TEST.node_test;
  } else if (set.has("requirements.txt") || set.has("pyproject.toml") || set.has("pytest.ini")) {
    out.build = ALLOWED_BUILD.python;
    out.test = ALLOWED_TEST.pytest;
  }
  return out;
}

export async function runSandbox(
  cfg: AgentConfig,
  hostWorkspace: string,
  argv: string[],
  timeoutMs: number,
  writable: boolean,
): Promise<ExecResult> {
  if (!cfg.hostDocker) {
    return runLocal(argv, hostWorkspace, timeoutMs);
  }
  const dockerArgs = [
    "run",
    "--rm",
    "--network",
    "none",
    "--memory",
    "1g",
    "--cpus",
    "1",
    "--pids-limit",
    "256",
    "--cap-drop",
    "ALL",
    "--security-opt",
    "no-new-privileges",
    "--user",
    "65532:65532",
    "--tmpfs",
    "/tmp:rw,exec,nosuid,size=512m",
    "-v",
    `${hostWorkspace}:/workspace:${writable ? "rw" : "ro"}`,
    "-w",
    "/workspace",
    cfg.sandboxImage,
    ...argv,
  ];
  return runCommand("docker", dockerArgs, timeoutMs, {});
}

async function runLocal(argv: string[], cwd: string, timeoutMs: number): Promise<ExecResult> {
  if (argv.length === 0) {
    return { ok: false, code: 1, stdout: "", stderr: "missing command", timed_out: false };
  }
  return runCommand(argv[0], argv.slice(1), timeoutMs, { cwd });
}

function runCommand(
  command: string,
  args: string[],
  timeoutMs: number,
  opts: { cwd?: string },
): Promise<ExecResult> {
  return new Promise((resolve) => {
    const child = spawn(command, args, {
      cwd: opts.cwd,
      env: { PATH: process.env.PATH || "/usr/bin:/bin", HOME: "/tmp", LANG: "C" },
    });
    let stdout = "";
    let stderr = "";
    let timedOut = false;
    const timer = setTimeout(() => {
      timedOut = true;
      child.kill("SIGKILL");
    }, timeoutMs);
    child.stdout.on("data", (chunk) => {
      stdout += String(chunk);
      if (stdout.length > 80_000) stdout = stdout.slice(-80_000);
    });
    child.stderr.on("data", (chunk) => {
      stderr += String(chunk);
      if (stderr.length > 80_000) stderr = stderr.slice(-80_000);
    });
    child.on("close", (code) => {
      clearTimeout(timer);
      const exit = code ?? 1;
      resolve({
        ok: !timedOut && exit === 0,
        code: exit,
        stdout: stdout.trim(),
        stderr: stderr.trim(),
        timed_out: timedOut,
      });
    });
    child.on("error", (err) => {
      clearTimeout(timer);
      resolve({ ok: false, code: 1, stdout: "", stderr: err.message, timed_out: false });
    });
  });
}

export async function runScannerDocker(
  scanner: string,
  hostWorkspace: string,
  hostOut: string,
  timeoutMs: number,
): Promise<ExecResult> {
  const images: Record<string, { image: string; args: string[] }> = {
    semgrep: {
      image: "semgrep/semgrep:1.97.0",
      args: ["semgrep", "scan", "--metrics", "off", "--disable-version-check", "--config", "p/default", "--json", "--output", "/out/semgrep.json", "/src"],
    },
    gitleaks: {
      image: "zricethezav/gitleaks:v8.21.2",
      args: ["detect", "--source", "/src", "--no-git", "--report-format", "json", "--report-path", "/out/gitleaks.json"],
    },
    trivy: {
      image: "aquasec/trivy:0.58.1",
      args: ["fs", "--scanners", "vuln,secret", "--quiet", "--format", "json", "--output", "/out/trivy.json", "/src"],
    },
  };
  const spec = images[scanner];
  if (!spec) {
    return { ok: false, code: 1, stdout: "", stderr: `scanner ${scanner} is not allowlisted for agent verification`, timed_out: false };
  }
  return runCommand(
    "docker",
    [
      "run",
      "--rm",
      "--network",
      "none",
      "--memory",
      "1536m",
      "--cpus",
      "1",
      "--pids-limit",
      "256",
      "--cap-drop",
      "ALL",
      "--security-opt",
      "no-new-privileges",
      "-v",
      `${hostWorkspace}:/src:ro`,
      "-v",
      `${hostOut}:/out`,
      spec.image,
      ...spec.args,
    ],
    timeoutMs,
    {},
  );
}
