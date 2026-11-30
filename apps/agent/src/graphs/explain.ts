import type { Redis } from "ioredis";
import type { AgentConfig } from "../config.js";
import { createLLM } from "../llm.js";
import { runTool, type ToolContext } from "../tools/index.js";
import type { JobRequest } from "../schemas.js";
import { runLoop } from "./loop.js";

export async function runExplain(cfg: AgentConfig, redis: Redis, req: JobRequest) {
  const llm = await createLLM(cfg, req.ollama_base_url, req.model, req.temperature);
  const ctx: ToolContext = {
    cfg,
    workspace: req.workspace,
    hostWorkspace: req.host_workspace,
    finding: req.finding,
    readOnly: true,
  };
  if (req.finding.file_path) {
    await runTool("read_file", ctx, {
      path: req.finding.file_path,
      start_line: Math.max(1, (req.finding.start_line || 1) - 20),
      end_line: (req.finding.end_line || req.finding.start_line || 1) + 40,
    });
  }
  const final = await runLoop({
    jobId: req.job_id,
    stateName: "ANALYZING",
    redis,
    llm,
    ctx,
    maxSteps: Math.min(req.max_steps, 6),
    system:
      "You are a BugCode Shield assistant. Use read-only tools only to inspect the repo copy. Never modify files. Never provide exploit payloads. Never mention tools, sandbox, retries, or verification. Reply with JSON only.",
    goal: `Suggest a concrete fix for this scanner finding. Inspect go.mod, package.json, lockfiles, or the reported source file as needed.

Finding:
${JSON.stringify(req.finding, null, 2)}

Native tool calling supported: ${llm.nativeTools ? "yes" : "no (use JSON actions)"}.`,
    doneHint: `When you have enough context, finish with JSON only:
{"done":true,"explanation":"1-3 sentences on what this finding means here","suggested_fix":"The exact change a developer should make. Name files. Include a code snippet or a version bump such as go get golang.org/x/net@latest. Do not mention tools."}`,
  });
  const suggested = String(final.suggested_fix || final.remediation_strategy || final.remediation || "");
  return {
    source: "ollama",
    model: llm.model,
    native_tools: llm.nativeTools,
    explanation: String(final.explanation || final.root_cause || "No explanation produced."),
    suggested_fix: suggested,
    remediation_strategy: suggested,
    root_cause: String(final.root_cause || ""),
    impact: String(final.impact || ""),
    false_positive: String(final.false_positive || ""),
  };
}
