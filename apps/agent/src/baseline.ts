import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";

/**
 * The workspace is writable by untrusted build and test commands. If its .git
 * lived there, that code could edit .git/config and have git run a command in
 * this process, which holds the Docker socket. The repository is therefore kept
 * next to the workspace, where the sandbox has no mount.
 */
function gitDir(workspace: string): string {
  return path.join(path.dirname(path.resolve(workspace)), "baseline.git");
}

function git(workspace: string, args: string[]): { ok: boolean; stdout: string } {
  const result = spawnSync(
    "git",
    [
      `--git-dir=${gitDir(workspace)}`,
      `--work-tree=${path.resolve(workspace)}`,
      "-c", "core.fsmonitor=false",
      "-c", "core.hooksPath=/dev/null",
      "-c", "user.name=BugCode Agent",
      "-c", "user.email=agent@bugcodeshield.local",
      ...args,
    ],
    {
      cwd: path.resolve(workspace),
      encoding: "utf8",
      maxBuffer: 64 * 1024 * 1024,
      env: { PATH: process.env.PATH || "/usr/bin:/bin", HOME: "/nonexistent", GIT_CONFIG_NOSYSTEM: "1", LANG: "C" },
    },
  );
  return { ok: result.status === 0, stdout: result.stdout || "" };
}

export function hasBaseline(workspace: string): boolean {
  return fs.existsSync(gitDir(workspace));
}

export function initBaseline(workspace: string): void {
  fs.rmSync(gitDir(workspace), { recursive: true, force: true });
  fs.rmSync(path.join(workspace, ".git"), { recursive: true, force: true });
  const ok =
    git(workspace, ["init", "-q"]).ok &&
    git(workspace, ["add", "-A"]).ok &&
    git(workspace, ["commit", "-q", "--allow-empty", "-m", "agent-baseline"]).ok;
  if (!ok) {
    throw new Error("could not record a baseline of the workspace");
  }
}

export function workspaceDiff(workspace: string, maxChars = 200_000): string {
  if (!hasBaseline(workspace)) return "";
  // A cut-off diff would no longer apply, so report an oversized one as an error.
  const { ok, stdout } = git(workspace, ["diff", "--no-ext-diff", "--no-textconv", "--no-color", "--unified=3"]);
  if (!ok) throw new Error("could not read the workspace diff");
  if (stdout.length > maxChars) throw new Error("the change is too large to review");
  return stdout;
}

export function rollback(workspace: string): boolean {
  if (!hasBaseline(workspace)) return false;
  return git(workspace, ["reset", "-q", "--hard", "HEAD"]).ok && git(workspace, ["clean", "-fdq"]).ok;
}
