import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { initBaseline, rollback, workspaceDiff } from "../src/baseline.ts";
import { applyUnifiedDiff } from "../src/patch.ts";

function workspace(): string {
  const root = path.join(fs.mkdtempSync(path.join(os.tmpdir(), "bcs-base-")), "workspace");
  fs.mkdirSync(root);
  fs.writeFileSync(path.join(root, "app.js"), "one\n");
  return root;
}

test("diff and rollback track the baseline", () => {
  const root = workspace();
  initBaseline(root);
  assert.equal(fs.existsSync(path.join(root, ".git")), false);
  assert.equal(workspaceDiff(root), "");
  fs.writeFileSync(path.join(root, "app.js"), "two\n");
  const diff = workspaceDiff(root);
  assert.match(diff, /-one\n\+two/);
  assert.equal(rollback(root), true);
  assert.equal(fs.readFileSync(path.join(root, "app.js"), "utf8"), "one\n");
  applyUnifiedDiff(root, diff);
  assert.equal(fs.readFileSync(path.join(root, "app.js"), "utf8"), "two\n");
});

test("git configuration written by sandboxed code is never used", () => {
  const root = workspace();
  initBaseline(root);
  const marker = path.join(path.dirname(root), "pwned");
  const evil = path.join(path.dirname(root), "evil.sh");
  fs.writeFileSync(evil, `#!/bin/sh\ntouch ${marker}\n`, { mode: 0o755 });
  fs.mkdirSync(path.join(root, ".git"));
  fs.writeFileSync(path.join(root, ".git", "HEAD"), "ref: refs/heads/main\n");
  fs.writeFileSync(path.join(root, ".git", "config"), `[core]\n\tfsmonitor = ${evil}\n[diff]\n\texternal = ${evil}\n`);
  fs.writeFileSync(path.join(root, "app.js"), "two\n");
  assert.match(workspaceDiff(root), /\+two/);
  rollback(root);
  assert.equal(fs.existsSync(marker), false);
});
