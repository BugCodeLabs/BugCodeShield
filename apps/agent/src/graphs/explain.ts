import type { Redis } from "ioredis";
import type { AgentConfig } from "../config.js";
import { createLLM } from "../llm.js";
import { suggestFromWorkspace } from "../code-suggestion.js";
import type { JobRequest } from "../schemas.js";
import { runLoop } from "./loop.js";
import type { ToolContext } from "../tools/index.js";

export async function runExplain(cfg: AgentConfig, redis: Redis, req: JobRequest) {
  const located = suggestFromWorkspace(req.workspace, req.finding);
  if (located?.suggested) {
    return result(located, explanationFor(req, located), cfg.ollamaModel || req.model, "locator");
  }

  const original = located?.original || String(req.finding.snippet || "").trim();
  const filePath = located?.file_path || req.finding.file_path || "";
  const startLine = located?.start_line || req.finding.start_line || 0;
  const endLine = located?.end_line || req.finding.end_line || startLine;

  const llm = await createLLM(cfg, req.ollama_base_url, req.model, req.temperature);
  const ctx: ToolContext = {
    cfg,
    workspace: req.workspace,
    hostWorkspace: req.host_workspace,
    finding: req.finding,
    readOnly: true,
  };
  const final = await runLoop({
    jobId: req.job_id,
    stateName: "ANALYZING",
    redis,
    llm,
    ctx,
    maxSteps: Math.min(req.max_steps, 4),
    system:
      "You suggest a code edit like an IDE. Return JSON only. Never mention tools. Never write exploit payloads. Replace only the given lines.",
    goal: `Finding:
${JSON.stringify(req.finding, null, 2)}

File: ${filePath || "(unknown)"}
Lines ${startLine || "?"}-${endLine || "?"}:
${original || "(read the file if needed)"}

Return a replacement for those exact lines.`,
    doneHint: `Finish with:
{"done":true,"explanation":"one sentence","suggested":"the replacement code only, same indentation"}`,
  });
  const suggested = String(final.suggested || final.suggested_fix || "").trim();
  return result(
    {
      file_path: filePath,
      start_line: Number(startLine || 0),
      end_line: Number(endLine || startLine || 0),
      original,
      suggested,
    },
    String(final.explanation || "").trim(),
    llm.model,
    "ollama",
  );
}

function explanationFor(req: JobRequest, hit: { file_path: string; start_line: number }): string {
  const cve = req.finding.cve || req.finding.rule_id;
  const rem = req.finding.remediation;
  if (rem) {
    return `${cve}: ${rem}. Change ${hit.file_path}:${hit.start_line}.`;
  }
  return `Apply this replacement at ${hit.file_path}:${hit.start_line}.`;
}

function result(
  hit: { file_path: string; start_line: number; end_line: number; original: string; suggested: string },
  explanation: string,
  model: string,
  source: string,
) {
  const suggestedFix = hit.suggested
    ? `${hit.file_path}:${hit.start_line}\n${hit.original}\n${hit.suggested}`
    : "";
  return {
    source,
    model,
    explanation,
    suggested_fix: suggestedFix,
    file_path: hit.file_path,
    start_line: hit.start_line,
    end_line: hit.end_line,
    original: hit.original,
    suggested: hit.suggested,
    remediation_strategy: suggestedFix,
  };
}
