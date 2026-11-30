import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { loadConfig } from "../src/config.ts";
import { pingOllama } from "../src/llm.ts";
import { runExplain } from "../src/graphs/explain.ts";
import type { Redis } from "ioredis";

test("explain agent inspects a sample finding with local Mistral", async (t) => {
  const cfg = loadConfig();
  const health = await pingOllama(cfg.ollamaBaseUrl, cfg.ollamaModel);
  if (!health.ok) {
    t.skip(health.error || "Ollama/Mistral is not available");
    return;
  }
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "bcs-explain-"));
  fs.writeFileSync(
    path.join(root, "app.js"),
    'app.get("/search", (req, res) => { eval("result = " + req.query.q); res.send(result); });\n',
  );
  const redis = { publish: async () => 1, disconnect: () => undefined } as unknown as Redis;
  try {
  const result = await runExplain(cfg, redis, {
    job_id: "00000000-0000-4000-8000-000000000001",
    workspace: root,
    host_workspace: root,
    scanners: ["semgrep"],
    model: cfg.ollamaModel,
    ollama_base_url: cfg.ollamaBaseUrl,
    max_steps: 4,
    max_retries: 1,
    temperature: 0,
    finding: {
      id: "f1",
      scan_id: "s1",
      project_id: "p1",
      scanner: "semgrep",
      rule_id: "javascript.lang.security.audit.eval-detected",
      title: "Use of eval",
      description: "eval executes attacker-controlled input",
      severity: "high",
      category: "vulnerability",
      file_path: "app.js",
      start_line: 1,
      end_line: 1,
      snippet: "eval(",
      fingerprint: "eval-1",
    },
  });
  assert.ok(String(result.explanation || result.root_cause).length > 20);
  } finally {
    redis.disconnect();
  }
});
