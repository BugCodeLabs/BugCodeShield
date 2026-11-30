import fs from "node:fs";
import path from "node:path";
import type { Redis } from "ioredis";
import type { AgentConfig } from "../config.js";
import { createLLM } from "../llm.js";
import { publishEvent } from "../events.js";
import { initBaseline, runTool, type ToolContext } from "../tools/index.js";
import type { JobRequest } from "../schemas.js";
import { evaluateVerification, workspaceDiff } from "../verify.js";
import { runLoop } from "./loop.js";

const cancelled = new Set<string>();

export function cancelJob(jobId: string) {
  cancelled.add(jobId);
}

function stopped(jobId: string) {
  return cancelled.has(jobId);
}

async function setState(redis: Redis, jobId: string, state: string, message: string, payload: Record<string, unknown> = {}) {
  await publishEvent(redis, { job_id: jobId, type: "state", state, message, payload });
}

export async function runRemediate(cfg: AgentConfig, redis: Redis, req: JobRequest) {
  cancelled.delete(req.job_id);
  const llm = await createLLM(cfg, req.ollama_base_url, req.model, req.temperature);
  initBaseline(req.workspace);
  const ctx: ToolContext = {
    cfg,
    workspace: req.workspace,
    hostWorkspace: req.host_workspace,
    finding: req.finding,
    readOnly: false,
  };

  await setState(redis, req.job_id, "PENDING", "Loaded finding into an isolated workspace");
  if (stopped(req.job_id)) return cancelledResult();

  await setState(redis, req.job_id, "ANALYZING", "Inspecting files and dependencies");
  if (req.finding.file_path) {
    await runTool("read_file", ctx, { path: req.finding.file_path });
  }
  await runTool("inspect_dependencies", ctx, {});
  const analysis = await runLoop({
    jobId: req.job_id,
    stateName: "ANALYZING",
    redis,
    llm,
    ctx: { ...ctx, readOnly: true },
    maxSteps: Math.min(8, req.max_steps),
    system: "You analyze scanner findings with read-only tools. JSON only. No exploits.",
    goal: `Find the root cause of:\n${JSON.stringify(req.finding)}`,
    doneHint: `Finish with {"done":true,"root_cause":"...","plan":"...","false_positive":"..."}`,
  });
  if (stopped(req.job_id)) return cancelledResult();

  await setState(redis, req.job_id, "PLANNING", "Preparing a remediation strategy", { analysis });
  const plan = await runLoop({
    jobId: req.job_id,
    stateName: "PLANNING",
    redis,
    llm,
    ctx: { ...ctx, readOnly: true },
    maxSteps: 6,
    system: "You plan a minimal secure fix. JSON only. Do not apply changes yet.",
    goal: `Write a remediation plan for:\n${JSON.stringify(req.finding)}\nAnalysis:\n${JSON.stringify(analysis)}`,
    doneHint: `Finish with {"done":true,"plan":"...","files":["..."]}`,
  });

  const baselineBuild = await runTool("run_build", ctx, {});
  const baselineTests = await runTool("run_tests", ctx, {});

  let lastFailure = "";
  let verification = evaluateVerification({ finding: req.finding, diff: "", scannerReport: null });
  let attempt = 0;

  while (attempt <= req.max_retries) {
    if (stopped(req.job_id)) return cancelledResult();
    attempt += 1;
    const state = attempt === 1 ? "FIXING" : "RETRYING";
    await setState(redis, req.job_id, state, attempt === 1 ? "Applying the proposed change in the sandbox" : `Retrying remediation (attempt ${attempt})`, {
      last_failure: lastFailure,
    });

    await runLoop({
      jobId: req.job_id,
      stateName: state,
      redis,
      llm,
      ctx,
      maxSteps: Math.min(10, req.max_steps),
      system:
        "You fix the finding inside an isolated copy. Use generate_patch then apply_patch. Minimal change. JSON only. No exploits. Never disable scanners or tests.",
      goal: `Apply a fix for:\n${JSON.stringify(req.finding)}\nPlan:\n${JSON.stringify(plan)}\nPrevious failure:\n${lastFailure || "none"}`,
      doneHint: `After apply_patch succeeds, finish with {"done":true,"summary":"..."}`,
    });

    await setState(redis, req.job_id, "TESTING", "Running allowlisted build and tests");
    const afterBuild = await runTool("run_build", ctx, {});
    const afterTests = await runTool("run_tests", ctx, {});

    await setState(redis, req.job_id, "VERIFYING", "Rescanning the sandbox and inspecting the diff");
    const scanner = await runTool("run_scanner", ctx, { scanner: req.finding.scanner });
    const diff = workspaceDiff(req.workspace);
    let report: unknown = null;
    const preview = scanner.data.report_preview;
    if (typeof preview === "string" && preview) {
      try {
        report = JSON.parse(preview);
      } catch {
        report = preview;
      }
    }
    verification = evaluateVerification({
      finding: req.finding,
      diff,
      baselineBuild: baselineBuild.data,
      afterBuild: afterBuild.data,
      baselineTests: baselineTests.data,
      afterTests: afterTests.data,
      scannerReport: report,
      scannerOk: scanner.ok,
    });

    const result = {
      model: llm.model,
      native_tools: llm.nativeTools,
      analysis,
      plan,
      attempt,
      diff,
      before: { build: baselineBuild.data, tests: baselineTests.data },
      after: { build: afterBuild.data, tests: afterTests.data, scanner: scanner.data },
      verification,
      root_cause: analysis.root_cause || plan.plan,
      remediation_plan: plan.plan || analysis.plan,
    };

    if (verification.verified) {
      const patchPath = path.join(path.dirname(req.workspace), "fix.patch");
      fs.writeFileSync(patchPath, diff, "utf8");
      await setState(redis, req.job_id, "AWAITING_APPROVAL", "Verified solution is ready for review", { verification });
      await publishEvent(redis, { job_id: req.job_id, type: "result", state: "AWAITING_APPROVAL", message: "verified", payload: result });
      return result;
    }

    lastFailure = verification.notes.join("; ");
    if (attempt > req.max_retries) {
      await setState(redis, req.job_id, "FAILED", "Verification failed after the retry limit", { verification });
      await publishEvent(redis, { job_id: req.job_id, type: "result", state: "FAILED", message: lastFailure, payload: result });
      return result;
    }
    await runTool("rollback_changes", ctx, {});
  }
  return { verification, error: "retry loop exited" };
}

function cancelledResult() {
  return { cancelled: true, verification: { verified: false, notes: ["cancelled"] } };
}
