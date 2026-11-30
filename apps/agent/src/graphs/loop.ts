import { Annotation, END, START, StateGraph } from "@langchain/langgraph";
import type { Redis } from "ioredis";
import type { LLMClient } from "../llm.js";
import { parseAction, toolCatalog } from "../parse-action.js";
import { logTool } from "../events.js";
import { runTool, toolNames, type ToolContext } from "../tools/index.js";

export const LoopState = Annotation.Root({
  steps: Annotation<number>({ reducer: (_, b) => b, default: () => 0 }),
  history: Annotation<string>({ reducer: (_, b) => b, default: () => "" }),
  done: Annotation<boolean>({ reducer: (_, b) => b, default: () => false }),
  final: Annotation<Record<string, unknown>>({ reducer: (_, b) => b, default: () => ({}) }),
  lastError: Annotation<string>({ reducer: (_, b) => b, default: () => "" }),
});

export type LoopOptions = {
  jobId: string;
  stateName: string;
  redis: Redis;
  llm: LLMClient;
  ctx: ToolContext;
  system: string;
  goal: string;
  maxSteps: number;
  doneHint: string;
};

export function buildLoopGraph(opts: LoopOptions) {
  const tools = toolNames(opts.ctx.readOnly);

  const think = async (state: typeof LoopState.State) => {
    const user = `${opts.goal}

Allowed tools:
${toolCatalog(tools)}

Conversation so far:
${state.history || "(none)"}

${opts.doneHint}

Reply with one JSON object only.`;
    let raw = "";
    try {
      raw = await opts.llm.complete(opts.system, user);
    } catch (err) {
      return { steps: state.steps + 1, lastError: err instanceof Error ? err.message : "llm failed", done: true };
    }
    try {
      const action = parseAction(raw);
      if (action.kind === "done") {
        return {
          done: true,
          final: action.payload,
          steps: state.steps + 1,
          history: state.history + "\nDONE " + JSON.stringify(action.payload).slice(0, 2000),
        };
      }
      const result = await runTool(action.tool, opts.ctx, action.input);
      await logTool(opts.redis, opts.jobId, opts.stateName, action.tool, result.ok, result.ok ? "ok" : String(result.data.error || "failed"));
      const observation = JSON.stringify(result.data).slice(0, 6000);
      return {
        steps: state.steps + 1,
        history: `${state.history}\nTOOL ${action.tool} ${JSON.stringify(action.input)}\nOBS ${observation}`,
        lastError: result.ok ? "" : String(result.data.error || ""),
      };
    } catch (err) {
      const message = err instanceof Error ? err.message : "invalid JSON";
      return {
        steps: state.steps + 1,
        history: `${state.history}\nINVALID ${raw.slice(0, 500)}\nERROR ${message}`,
        lastError: message,
      };
    }
  };

  const graph = new StateGraph(LoopState)
    .addNode("think", think)
    .addEdge(START, "think")
    .addConditionalEdges("think", (state) => (state.done || state.steps >= opts.maxSteps ? "end" : "loop"), {
      loop: "think",
      end: END,
    });

  return graph.compile();
}

export async function runLoop(opts: LoopOptions): Promise<Record<string, unknown>> {
  const app = buildLoopGraph(opts);
  const result = await app.invoke({}, { recursionLimit: Math.max(opts.maxSteps * 2, 8) });
  if (result.done && result.final && Object.keys(result.final).length > 0) {
    return result.final;
  }
  return {
    explanation: String(result.history || "").slice(-4000),
    error: result.lastError || "agent stopped without a final JSON result",
    unverified: true,
  };
}
