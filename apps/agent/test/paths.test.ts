import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { PathError, safeJoin } from "../src/paths.ts";

test("blocks path traversal", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "bcs-agent-"));
  fs.writeFileSync(path.join(root, "app.js"), "ok");
  assert.equal(path.basename(safeJoin(root, "app.js")), "app.js");
  assert.throws(() => safeJoin(root, "../secret"), PathError);
  assert.throws(() => safeJoin(root, "/etc/passwd"), PathError);
});

test("blocks symlinks that leave the workspace, dangling ones included", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "bcs-agent-"));
  const outside = fs.mkdtempSync(path.join(os.tmpdir(), "bcs-outside-"));
  fs.symlinkSync(outside, path.join(root, "dir"));
  fs.symlinkSync(path.join(outside, "missing"), path.join(root, "dangling"));
  assert.throws(() => safeJoin(root, "dir/file"), PathError);
  assert.throws(() => safeJoin(root, "dir/new/deep/file"), PathError);
  assert.throws(() => safeJoin(root, "dangling"), PathError);
  assert.equal(safeJoin(root, "new/deep/file.js"), path.join(fs.realpathSync(root), "new/deep/file.js"));
});
