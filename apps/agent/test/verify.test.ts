import assert from "node:assert/strict";
import { test } from "node:test";
import { evaluateVerification } from "../src/verify.ts";

test("rejects scanner-disable diffs", () => {
  const result = evaluateVerification({
    finding: {
      id: "1",
      scan_id: "s",
      project_id: "p",
      scanner: "semgrep",
      rule_id: "eval",
      title: "eval",
      description: "",
      severity: "high",
      file_path: "app.js",
      fingerprint: "abc",
    },
    diff: "+++ b/app.js\n+eval(q); // nosemgrep\n",
    scannerReport: { results: [] },
    scannerOk: true,
  });
  assert.equal(result.rules_not_weakened, false);
  assert.equal(result.verified, false);
});

test("requires the finding path in the diff", () => {
  const result = evaluateVerification({
    finding: {
      id: "1",
      scan_id: "s",
      project_id: "p",
      scanner: "semgrep",
      rule_id: "eval",
      title: "eval",
      description: "",
      severity: "high",
      file_path: "app.js",
      fingerprint: "abc",
    },
    diff: "+++ b/README.md\n+# hi\n",
    scannerReport: { results: [] },
    scannerOk: true,
  });
  assert.equal(result.changes_relevant, false);
});
