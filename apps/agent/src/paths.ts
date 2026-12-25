import fs from "node:fs";
import path from "node:path";

export class PathError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "PathError";
  }
}

export function workspaceRoot(root: string): string {
  const resolved = path.resolve(root);
  if (!fs.existsSync(resolved)) {
    throw new PathError("workspace is missing");
  }
  return fs.realpathSync.native(resolved);
}

export function safeJoin(root: string, rel: string): string {
  const base = workspaceRoot(root);
  const cleaned = String(rel || "").replace(/\\/g, "/").trim();
  if (!cleaned || cleaned === ".") {
    return base;
  }
  if (path.isAbsolute(cleaned) || cleaned.startsWith("/")) {
    throw new PathError("absolute paths are not allowed");
  }
  if (cleaned.includes("\0")) {
    throw new PathError("invalid path");
  }
  const joined = path.resolve(base, cleaned);
  const realBase = base.endsWith(path.sep) ? base : base + path.sep;
  if (joined !== base && !joined.startsWith(realBase)) {
    throw new PathError("path escapes the isolated workspace");
  }
  // Resolve the deepest part that exists. lstat also sees a dangling symlink,
  // which existsSync reports as missing even though a write would follow it.
  let existing = joined;
  while (existing !== base && !fs.lstatSync(existing, { throwIfNoEntry: false })) {
    existing = path.dirname(existing);
  }
  let real: string;
  try {
    real = fs.realpathSync.native(existing);
  } catch {
    throw new PathError("symbolic link cannot be resolved");
  }
  if (real !== base && !real.startsWith(realBase)) {
    throw new PathError("symbolic link escapes the isolated workspace");
  }
  return path.join(real, path.relative(existing, joined));
}

export function toRel(root: string, abs: string): string {
  const base = workspaceRoot(root);
  const rel = path.relative(base, abs).replace(/\\/g, "/");
  if (rel.startsWith("..")) {
    throw new PathError("path escapes the isolated workspace");
  }
  return rel || ".";
}
