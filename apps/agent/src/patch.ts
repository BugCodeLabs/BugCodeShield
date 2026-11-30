import fs from "node:fs";
import path from "node:path";
import { PathError, safeJoin, toRel } from "./paths.js";

export type DiffFile = {
  path: string;
  original: string;
  patched: string;
};

const MAX_DIFF_BYTES = 200_000;
const MAX_FILE_BYTES = 1_048_576;

export function parseUnifiedDiff(diff: string): { files: string[]; hunks: number } {
  const files = new Set<string>();
  let hunks = 0;
  for (const line of diff.split(/\r?\n/)) {
    const plus = line.match(/^\+\+\+ [ab]\/(.+)$/);
    const minus = line.match(/^--- [ab]\/(.+)$/);
    if (plus) files.add(plus[1]);
    if (minus && minus[1] !== "/dev/null") files.add(minus[1]);
    if (line.startsWith("@@")) hunks += 1;
  }
  return { files: [...files], hunks };
}

export function applyUnifiedDiff(root: string, diff: string): DiffFile[] {
  if (Buffer.byteLength(diff, "utf8") > MAX_DIFF_BYTES) {
    throw new PathError("diff is too large");
  }
  const files: DiffFile[] = [];
  const blocks = splitFiles(diff);
  if (blocks.length === 0) {
    throw new PathError("diff did not contain any file hunks");
  }
  for (const block of blocks) {
    if (block.newPath === "/dev/null") {
      throw new PathError("deleting files is not allowed");
    }
    const rel = block.newPath.replace(/^[ab]\//, "");
    const abs = safeJoin(root, rel);
    const original = fs.existsSync(abs) ? fs.readFileSync(abs, "utf8") : "";
    if (Buffer.byteLength(original, "utf8") > MAX_FILE_BYTES) {
      throw new PathError("file is too large to patch");
    }
    const patched = applyHunks(original, block.hunks);
    if (Buffer.byteLength(patched, "utf8") > MAX_FILE_BYTES) {
      throw new PathError("patched file would be too large");
    }
    fs.mkdirSync(path.dirname(abs), { recursive: true });
    fs.writeFileSync(abs, patched, "utf8");
    files.push({ path: toRel(root, abs), original, patched });
  }
  return files;
}

type Hunk = { oldStart: number; lines: string[] };
type FileBlock = { newPath: string; hunks: Hunk[] };

function splitFiles(diff: string): FileBlock[] {
  const lines = diff.split(/\r?\n/);
  const files: FileBlock[] = [];
  let current: FileBlock | null = null;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (line.startsWith("diff --git ")) {
      current = null;
      continue;
    }
    const plus = line.match(/^\+\+\+ (.+)$/);
    if (plus) {
      const newPath = plus[1].replace(/^[ab]\//, "");
      current = { newPath, hunks: [] };
      files.push(current);
      continue;
    }
    const hunk = line.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/);
    if (hunk && current) {
      const body: string[] = [];
      i += 1;
      while (i < lines.length && /^[ +\-\\]/.test(lines[i]) && !lines[i].startsWith("diff ") && !lines[i].startsWith("@@")) {
        body.push(lines[i]);
        i += 1;
      }
      i -= 1;
      current.hunks.push({ oldStart: Number(hunk[1]), lines: body });
    }
  }
  return files;
}

function applyHunks(original: string, hunks: Hunk[]): string {
  const src = original.split(/\n/);
  let out: string[] = [];
  let cursor = 0;
  for (const hunk of hunks) {
    const start = Math.max(0, hunk.oldStart - 1);
    out = out.concat(src.slice(cursor, start));
    cursor = start;
    for (const line of hunk.lines) {
      if (line.startsWith(" ")) {
        if (src[cursor] !== line.slice(1) && src[cursor] !== undefined) {
          throw new PathError("patch context did not match the file");
        }
        out.push(line.slice(1));
        cursor += 1;
      } else if (line.startsWith("-")) {
        if (src[cursor] !== line.slice(1) && src[cursor] !== undefined) {
          throw new PathError("patch removal did not match the file");
        }
        cursor += 1;
      } else if (line.startsWith("+")) {
        out.push(line.slice(1));
      }
    }
  }
  out = out.concat(src.slice(cursor));
  return out.join("\n");
}

export function gitDiff(root: string, files: DiffFile[]): string {
  return files
    .map((file) => {
      const a = file.original.split("\n");
      const b = file.patched.split("\n");
      const lines = [`--- a/${file.path}`, `+++ b/${file.path}`, `@@ -1,${a.length} +1,${b.length} @@`];
      for (const line of a) lines.push(`-${line}`);
      for (const line of b) lines.push(`+${line}`);
      return lines.join("\n");
    })
    .join("\n");
}
