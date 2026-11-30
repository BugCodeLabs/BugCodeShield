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
