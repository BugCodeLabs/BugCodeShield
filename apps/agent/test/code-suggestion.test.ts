import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { packageName, suggestFromWorkspace, targetVersion } from "../src/code-suggestion.ts";

test("parses trivy upgrade text", () => {
  const finding = {
    id: "1",
    scan_id: "s",
    project_id: "p",
    scanner: "trivy",
    rule_id: "CVE-2026-39830",
    title: "golang.org/x/crypto/ssh: Denial of Service",
    description: "golang.org/x/crypto v0.31.0 resource leak",
    severity: "high",
    remediation: "Upgrade golang.org/x/crypto to 0.52.0",
  };
  assert.equal(packageName(finding), "golang.org/x/crypto");
  assert.equal(targetVersion(finding), "0.52.0");
});

test("points at the exact go.mod line and replacement", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "bcs-suggest-"));
  fs.writeFileSync(
    path.join(root, "go.mod"),
    `module example

go 1.22

require (
	github.com/go-chi/chi/v5 v5.2.1
	golang.org/x/crypto v0.31.0
)
`,
  );
  const hit = suggestFromWorkspace(root, {
    id: "1",
    scan_id: "s",
    project_id: "p",
    scanner: "trivy",
    rule_id: "CVE-2026-39830",
    title: "golang.org/x/crypto/ssh: Denial of Service",
    description: "golang.org/x/crypto v0.31.0 resource leak",
    severity: "high",
    file_path: "go.mod",
    remediation: "Upgrade golang.org/x/crypto to 0.52.0",
  });
  assert.ok(hit);
  assert.equal(hit.file_path, "go.mod");
  assert.equal(hit.start_line, 7);
  assert.equal(hit.original, "\tgolang.org/x/crypto v0.31.0");
  assert.equal(hit.suggested, "\tgolang.org/x/crypto v0.52.0");
});

test("reads the reported source lines for a code finding", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "bcs-suggest-src-"));
  fs.writeFileSync(path.join(root, "app.js"), 'eval(req.query.q);\nnext();\n');
  const hit = suggestFromWorkspace(root, {
    id: "1",
    scan_id: "s",
    project_id: "p",
    scanner: "semgrep",
    rule_id: "eval",
    title: "Use of eval",
    description: "eval",
    severity: "high",
    file_path: "app.js",
    start_line: 1,
    end_line: 1,
  });
  assert.ok(hit);
  assert.equal(hit.start_line, 1);
  assert.equal(hit.original, "eval(req.query.q);");
});
