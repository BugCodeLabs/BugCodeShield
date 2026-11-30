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
  if (fs.existsSync(joined)) {
    const real = fs.realpathSync.native(joined);
    if (real !== base && !real.startsWith(realBase)) {
      throw new PathError("symbolic link escapes the isolated workspace");
    }
    return real;
  }
  const parent = path.dirname(joined);
  if (fs.existsSync(parent)) {
    const realParent = fs.realpathSync.native(parent);
    if (realParent !== base && !realParent.startsWith(realBase) && realParent !== base) {
      throw new PathError("symbolic link escapes the isolated workspace");
    }
  }
  return joined;
}

export function toRel(root: string, abs: string): string {
  const base = workspaceRoot(root);
  const rel = path.relative(base, abs).replace(/\\/g, "/");
  if (rel.startsWith("..")) {
    throw new PathError("path escapes the isolated workspace");
  }
  return rel || ".";
}
