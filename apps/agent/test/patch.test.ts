import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { applyUnifiedDiff } from "../src/patch.ts";

test("applies a unified hunk", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "bcs-patch-"));
  fs.writeFileSync(path.join(root, "app.js"), "eval(q);\n");
  const diff = `--- a/app.js
+++ b/app.js
@@ -1,1 +1,1 @@
-eval(q);
+JSON.parse(q);
`;
  const files = applyUnifiedDiff(root, diff);
  assert.equal(files[0].path, "app.js");
  assert.equal(fs.readFileSync(path.join(root, "app.js"), "utf8"), "JSON.parse(q);\n");
});
