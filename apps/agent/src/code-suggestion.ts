import fs from "node:fs";
import path from "node:path";

export type SuggestionFinding = {
  title?: string;
  description?: string;
  remediation?: string | null;
  file_path?: string | null;
  start_line?: number | null;
  end_line?: number | null;
};

export type CodeSuggestion = {
  file_path: string;
  start_line: number;
  end_line: number;
  original: string;
  suggested: string;
};

const VERSION = /v?\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.]+)?/;

export function suggestFromWorkspace(workspace: string, finding: SuggestionFinding): CodeSuggestion | null {
  const filePath = preferredManifest(workspace, finding.file_path || "");
  if (!filePath) {
    return suggestFromSourceLines(workspace, finding);
  }
  const abs = path.join(workspace, filePath);
  if (!fs.existsSync(abs) || !fs.statSync(abs).isFile()) {
    return suggestFromSourceLines(workspace, finding);
  }
  const lines = fs.readFileSync(abs, "utf8").split(/\r?\n/);
  const pkg = packageName(finding);
  const nextVersion = targetVersion(finding);
  if (!pkg || !nextVersion) {
    return suggestFromSourceLines(workspace, finding);
  }
  const index = findPackageLine(lines, pkg, filePath);
  if (index < 0) {
    return suggestFromSourceLines(workspace, finding);
  }
  const original = lines[index] ?? "";
  const suggested = replaceVersion(original, nextVersion, filePath);
  if (!suggested || suggested === original) {
    return null;
  }
  return {
    file_path: filePath,
    start_line: index + 1,
    end_line: index + 1,
    original,
    suggested,
  };
}

export function packageName(finding: SuggestionFinding): string {
  const rem = String(finding.remediation || "");
  const upgrade = rem.match(/upgrade\s+(\S+?)(?:\s+to\s+|\s*$)/i);
  if (upgrade?.[1] && !upgrade[1].includes("://")) {
    return stripPkg(upgrade[1]);
  }
  const desc = String(finding.description || "");
  const descPkg = desc.match(/^(\S+)\s+v?\d+\.\d+/);
  if (descPkg?.[1]) {
    return stripPkg(descPkg[1]);
  }
  const title = String(finding.title || "");
  const beforeColon = title.split(":")[0]?.trim() || "";
  if (beforeColon.includes("/") || beforeColon.includes(".")) {
    return stripPkg(beforeColon);
  }
  return "";
}

export function targetVersion(finding: SuggestionFinding): string {
  const rem = String(finding.remediation || "");
  const to = rem.match(/\bto\s+v?(\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.]+)?)/i);
  if (to?.[1]) {
    return to[1];
  }
  const first = rem.match(VERSION);
  return first ? first[0].replace(/^v/, "") : "";
}

function stripPkg(raw: string): string {
  return raw.replace(/[@^~>=<]/g, "").replace(/[,;]+$/, "").trim();
}

function preferredManifest(workspace: string, reported: string): string {
  const rel = reported.replace(/\\/g, "/").replace(/^\.\//, "");
  if (!rel) {
    return exists(workspace, "go.mod") ? "go.mod" : "";
  }
  const base = path.basename(rel).toLowerCase();
  if (base === "go.sum") {
    return exists(workspace, swapName(rel, "go.mod")) ? swapName(rel, "go.mod") : rel;
  }
  if (base === "package-lock.json" || base === "yarn.lock" || base === "pnpm-lock.yaml") {
    const pkg = swapName(rel, "package.json");
    return exists(workspace, pkg) ? pkg : rel;
  }
  return rel;
}

function swapName(rel: string, name: string): string {
  const dir = path.posix.dirname(rel.replace(/\\/g, "/"));
  return dir === "." ? name : `${dir}/${name}`;
}

function exists(workspace: string, rel: string): boolean {
  try {
    return fs.statSync(path.join(workspace, rel)).isFile();
  } catch {
    return false;
  }
}

function findPackageLine(lines: string[], pkg: string, filePath: string): number {
  const names = packageCandidates(pkg);
  const base = path.basename(filePath).toLowerCase();
  for (const name of names) {
    const idx = lines.findIndex((line) => lineMentions(line, name, base));
    if (idx >= 0) {
      return idx;
    }
  }
  return -1;
}

function packageCandidates(pkg: string): string[] {
  const out: string[] = [];
  let current = pkg;
  while (current) {
    out.push(current);
    const slash = current.lastIndexOf("/");
    if (slash <= 0) {
      break;
    }
    current = current.slice(0, slash);
  }
  return out;
}

function lineMentions(line: string, pkg: string, basename: string): boolean {
  const trimmed = line.trim();
  if (!trimmed || trimmed.startsWith("//") || trimmed.startsWith("#")) {
    return false;
  }
  if (basename === "go.mod" || basename === "go.sum") {
    return new RegExp(`(^|\\s)${escapeReg(pkg)}\\s+v?\\d`).test(trimmed);
  }
  if (basename === "package.json") {
    return new RegExp(`"${escapeReg(pkg)}"\\s*:`).test(trimmed);
  }
  if (basename === "requirements.txt" || basename === "pyproject.toml") {
    return trimmed.toLowerCase().startsWith(pkg.toLowerCase());
  }
  return trimmed.includes(pkg) && VERSION.test(trimmed);
}

function replaceVersion(line: string, version: string, filePath: string): string {
  const base = path.basename(filePath).toLowerCase();
  const next = base === "go.mod" || base === "go.sum" ? `v${version.replace(/^v/, "")}` : version.replace(/^v/, "");
  if (!VERSION.test(line)) {
    return line;
  }
  return line.replace(VERSION, next);
}

function suggestFromSourceLines(workspace: string, finding: SuggestionFinding): CodeSuggestion | null {
  const rel = String(finding.file_path || "").replace(/\\/g, "/").replace(/^\.\//, "");
  if (!rel || !finding.start_line) {
    return null;
  }
  const abs = path.join(workspace, rel);
  if (!fs.existsSync(abs) || !fs.statSync(abs).isFile()) {
    return null;
  }
  const lines = fs.readFileSync(abs, "utf8").split(/\r?\n/);
  const start = Math.max(1, finding.start_line);
  const end = Math.max(start, finding.end_line || start);
  const slice = lines.slice(start - 1, end);
  if (slice.length === 0) {
    return null;
  }
  return {
    file_path: rel,
    start_line: start,
    end_line: end,
    original: slice.join("\n"),
    suggested: "",
  };
}

function escapeReg(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}
