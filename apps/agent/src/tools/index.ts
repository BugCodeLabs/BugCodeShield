import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import type { AgentConfig } from "../config.js";
import { PathError, safeJoin, toRel } from "../paths.js";
import { shouldSkipRel } from "../skip.js";
import {
  applyPatchInput,
  generatePatchInput,
  inspectDependenciesInput,
  listFilesInput,
  readFileInput,
  runScannerInput,
  searchCodeInput,
  updateDependencyInput,
  type Finding,
} from "../schemas.js";
import { applyUnifiedDiff, parseUnifiedDiff } from "../patch.js";
import { detectCommands, runSandbox, runScannerDocker } from "../sandbox.js";

export type ToolResult = { ok: boolean; data: Record<string, unknown> };

export type ToolContext = {
  cfg: AgentConfig;
  workspace: string;
  hostWorkspace: string;
  finding: Finding;
  readOnly: boolean;
  proposedDiff?: string;
};

export type ToolFn = (ctx: ToolContext, input: Record<string, unknown>) => Promise<ToolResult>;

const READ_ONLY = new Set([
  "list_files",
  "read_file",
  "search_code",
  "inspect_dependencies",
  "read_finding",
  "git_diff",
]);

export function toolNames(readOnly: boolean): string[] {
  const names = [...READ_ONLY];
  if (!readOnly) {
    names.push(
      "generate_patch",
      "apply_patch",
      "update_dependency",
      "run_build",
      "run_tests",
      "run_scanner",
      "rollback_changes",
    );
  }
  return names;
}

export async function runTool(name: string, ctx: ToolContext, input: Record<string, unknown>): Promise<ToolResult> {
  if (ctx.readOnly && !READ_ONLY.has(name)) {
    return { ok: false, data: { error: `${name} is not allowed during explanation` } };
  }
  const fn = registry[name];
  if (!fn) {
    return { ok: false, data: { error: `unknown tool ${name}` } };
  }
  try {
    return await fn(ctx, input);
  } catch (err) {
    const message = err instanceof PathError || err instanceof Error ? err.message : "tool failed";
    return { ok: false, data: { error: message } };
  }
}

const registry: Record<string, ToolFn> = {
  list_files: async (ctx, raw) => {
    const input = listFilesInput.parse(raw);
    const dir = safeJoin(ctx.workspace, input.path);
    const entries: { path: string; type: string }[] = [];
    walk(dir, ctx.workspace, entries, input.max_entries);
    return { ok: true, data: { entries } };
  },
  read_file: async (ctx, raw) => {
    const input = readFileInput.parse(raw);
    const abs = safeJoin(ctx.workspace, input.path);
    const stat = fs.statSync(abs);
    if (!stat.isFile()) return { ok: false, data: { error: "not a file" } };
    if (stat.size > 400_000) return { ok: false, data: { error: "file too large" } };
    const lines = fs.readFileSync(abs, "utf8").split(/\n/);
    const start = Math.max(1, input.start_line || 1);
    const end = Math.min(lines.length, input.end_line || Math.min(lines.length, start + 160));
    const content = lines.slice(start - 1, end).map((line, i) => `${start + i}|${line}`).join("\n");
    return { ok: true, data: { path: toRel(ctx.workspace, abs), start, end, content } };
  },
  search_code: async (ctx, raw) => {
    const input = searchCodeInput.parse(raw);
    const abs = safeJoin(ctx.workspace, input.path);
    const matches: { path: string; line: number; text: string }[] = [];
    const needle = input.query.toLowerCase();
    walkFiles(abs, ctx.workspace, (file, rel) => {
      if (matches.length >= input.max_matches) return;
      const text = fs.readFileSync(file, "utf8");
      text.split(/\n/).forEach((line, idx) => {
        if (matches.length >= input.max_matches) return;
        if (line.toLowerCase().includes(needle)) {
          matches.push({ path: rel, line: idx + 1, text: line.slice(0, 240) });
        }
      });
    });
    return { ok: true, data: { matches } };
  },
  inspect_dependencies: async (ctx, raw) => {
    const input = inspectDependenciesInput.parse(raw);
    const dir = safeJoin(ctx.workspace, input.path);
    const manifests = ["package.json", "go.mod", "requirements.txt", "pyproject.toml", "pom.xml", "Cargo.toml"];
    const found: Record<string, string> = {};
    for (const name of manifests) {
      const file = path.join(dir, name);
      if (fs.existsSync(file) && fs.statSync(file).isFile()) {
        found[name] = fs.readFileSync(file, "utf8").slice(0, 8000);
      }
    }
    return { ok: true, data: { manifests: found } };
  },
  read_finding: async (ctx) => {
    return { ok: true, data: { finding: ctx.finding } };
  },
  generate_patch: async (ctx, raw) => {
    const input = generatePatchInput.parse(raw);
    const parsed = parseUnifiedDiff(input.diff);
    if (parsed.files.length === 0) return { ok: false, data: { error: "diff contained no files" } };
    for (const file of parsed.files) {
      safeJoin(ctx.workspace, file);
    }
    ctx.proposedDiff = input.diff;
    return { ok: true, data: { files: parsed.files, hunks: parsed.hunks, stored: true } };
  },
  apply_patch: async (ctx, raw) => {
    const input = applyPatchInput.parse(raw);
    const diff = input.diff || ctx.proposedDiff;
    if (!diff) return { ok: false, data: { error: "no diff available; call generate_patch first" } };
    const files = applyUnifiedDiff(ctx.workspace, diff);
    ctx.proposedDiff = diff;
    return { ok: true, data: { files: files.map((f) => f.path) } };
  },
  update_dependency: async (ctx, raw) => {
    const input = updateDependencyInput.parse(raw);
    const abs = safeJoin(ctx.workspace, input.manifest);
    const text = fs.readFileSync(abs, "utf8");
    const pkg = input.package.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    let next = text;
    if (input.manifest.endsWith("package.json")) {
      const re = new RegExp(`("${pkg}"\\s*:\\s*")([^"]+)(")`);
      if (!re.test(text)) return { ok: false, data: { error: "package not found in manifest" } };
      next = text.replace(re, `$1${input.version}$3`);
    } else if (input.manifest.endsWith("requirements.txt")) {
      const re = new RegExp(`^(${pkg})(==|>=|<=|~=)(\\S+)`, "m");
      if (!re.test(text)) return { ok: false, data: { error: "package not found in manifest" } };
      next = text.replace(re, `$1==${input.version}`);
    } else if (input.manifest.endsWith("go.mod")) {
      const re = new RegExp(`(${pkg}\\s+)v?\\S+`);
      if (!re.test(text)) return { ok: false, data: { error: "module not found in go.mod" } };
      next = text.replace(re, `$1${input.version}`);
    } else {
      return { ok: false, data: { error: "manifest type is not allowlisted" } };
    }
    fs.writeFileSync(abs, next, "utf8");
    return { ok: true, data: { path: input.manifest, package: input.package, version: input.version } };
  },
  run_build: async (ctx) => {
    const files = topFiles(ctx.workspace);
    const cmds = detectCommands(files);
    if (!cmds.build) return { ok: true, data: { skipped: true, reason: "no allowlisted build command for this project" } };
    const result = await runSandbox(ctx.cfg, ctx.hostWorkspace, cmds.build, 180_000, true);
    return { ok: result.ok, data: { ...result, command: cmds.build } };
  },
  run_tests: async (ctx) => {
    const files = topFiles(ctx.workspace);
    const cmds = detectCommands(files);
    if (!cmds.test) return { ok: true, data: { skipped: true, reason: "no allowlisted test command for this project" } };
    const result = await runSandbox(ctx.cfg, ctx.hostWorkspace, cmds.test, 180_000, true);
    return { ok: result.ok, data: { ...result, command: cmds.test } };
  },
  run_scanner: async (ctx, raw) => {
    const input = runScannerInput.parse(raw);
    const scanner = (input.scanner || ctx.finding.scanner || "semgrep").toLowerCase();
    const outDir = path.join(path.dirname(ctx.hostWorkspace), "scan-out", scanner);
    fs.mkdirSync(outDir, { recursive: true });
    const result = await runScannerDocker(scanner, ctx.hostWorkspace, outDir, 240_000);
    const report = readFirstJson(outDir);
    return {
      ok: result.ok || Boolean(report),
      data: { ...result, scanner, report_preview: report ? JSON.stringify(report).slice(0, 4000) : "" },
    };
  },
  git_diff: async (ctx) => {
    const diff = gitWorkspaceDiff(ctx.workspace);
    return { ok: true, data: { diff, empty: !diff.trim() } };
  },
  rollback_changes: async (ctx) => {
    const git = path.join(ctx.workspace, ".git");
    if (!fs.existsSync(git)) {
      return { ok: false, data: { error: "no baseline commit in workspace" } };
    }
    spawnSync("git", ["-C", ctx.workspace, "reset", "--hard", "HEAD"], { encoding: "utf8" });
    spawnSync("git", ["-C", ctx.workspace, "clean", "-fd"], { encoding: "utf8" });
    ctx.proposedDiff = undefined;
    return { ok: true, data: { rolled_back: true } };
  },
};

function topFiles(root: string): string[] {
  return fs.readdirSync(root).filter((name) => !shouldSkipRel(name));
}

function walk(dir: string, root: string, out: { path: string; type: string }[], max: number): void {
  if (out.length >= max) return;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (out.length >= max) return;
    const abs = path.join(dir, entry.name);
    const rel = toRel(root, abs);
    if (shouldSkipRel(rel)) continue;
    out.push({ path: rel, type: entry.isDirectory() ? "dir" : "file" });
    if (entry.isDirectory()) walk(abs, root, out, max);
  }
}

function walkFiles(dir: string, root: string, visit: (abs: string, rel: string) => void): void {
  if (!fs.existsSync(dir)) return;
  const stat = fs.statSync(dir);
  if (stat.isFile()) {
    visit(dir, toRel(root, dir));
    return;
  }
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const abs = path.join(dir, entry.name);
    const rel = toRel(root, abs);
    if (shouldSkipRel(rel)) continue;
    if (entry.isDirectory()) walkFiles(abs, root, visit);
    else if (entry.isFile() && fs.statSync(abs).size < 400_000) visit(abs, rel);
  }
}

function readFirstJson(dir: string): unknown {
  if (!fs.existsSync(dir)) return null;
  for (const name of fs.readdirSync(dir)) {
    if (!name.endsWith(".json")) continue;
    try {
      return JSON.parse(fs.readFileSync(path.join(dir, name), "utf8"));
    } catch {
      return null;
    }
  }
  return null;
}

function gitWorkspaceDiff(root: string): string {
  if (!fs.existsSync(path.join(root, ".git"))) return "";
  const result = spawnSync("git", ["-C", root, "diff", "--unified=3"], { encoding: "utf8" });
  return (result.stdout || "").slice(0, 100_000);
}

export function initBaseline(workspace: string): void {
  spawnSync("git", ["-C", workspace, "init", "-q"], { encoding: "utf8" });
  spawnSync("git", ["-C", workspace, "config", "user.email", "agent@bugcodeshield.local"], { encoding: "utf8" });
  spawnSync("git", ["-C", workspace, "config", "user.name", "BugCode Agent"], { encoding: "utf8" });
  spawnSync("git", ["-C", workspace, "add", "-A"], { encoding: "utf8" });
  spawnSync("git", ["-C", workspace, "commit", "-qm", "agent-baseline"], { encoding: "utf8" });
}
