import { ChatOllama } from "@langchain/ollama";
import { z } from "zod";
import type { AgentConfig } from "./config.js";

export type LLMClient = {
  model: string;
  nativeTools: boolean;
  complete: (system: string, user: string) => Promise<string>;
};

const pingTool = {
  name: "ping",
  description: "Health check tool",
  schema: z.object({}),
};

export async function pingOllama(baseUrl: string, model: string): Promise<{ ok: boolean; error?: string; models?: string[] }> {
  try {
    const tags = await fetch(`${baseUrl.replace(/\/$/, "")}/api/tags`, { signal: AbortSignal.timeout(4000) });
    if (!tags.ok) {
      return { ok: false, error: `Ollama returned HTTP ${tags.status}` };
    }
    const body = (await tags.json()) as { models?: { name?: string }[] };
    const models = (body.models || []).map((item) => String(item.name || "")).filter(Boolean);
    const hasModel = models.some((name) => name === model || name.startsWith(model.split(":")[0]));
    if (!hasModel) {
      return {
        ok: false,
        models,
        error: `Model ${model} is not installed. Run: ollama pull ${model}`,
      };
    }
    return { ok: true, models };
  } catch (err) {
    return { ok: false, error: err instanceof Error ? err.message : "Ollama is unreachable" };
  }
}

export async function createCompleter(cfg: AgentConfig, baseUrl: string, model: string, temperature: number): Promise<LLMClient> {
  const url = (baseUrl || cfg.ollamaBaseUrl).replace(/\/$/, "");
  const id = model || cfg.ollamaModel;
  const health = await pingOllama(url, id);
  if (!health.ok) {
    throw new Error(health.error || "Ollama is unreachable");
  }
  const chat = new ChatOllama({
    baseUrl: url,
    model: id,
    temperature,
  });
  return {
    model: id,
    nativeTools: false,
    complete: async (system, user) => {
      const result = await chat.invoke([
        { role: "system", content: system },
        { role: "user", content: user },
      ]);
      const content = result.content;
      if (typeof content === "string") return content;
      if (Array.isArray(content)) {
        return content
          .map((part) => (typeof part === "string" ? part : "text" in part ? String(part.text) : ""))
          .join("");
      }
      return String(content ?? "");
    },
  };
}

export async function createLLM(cfg: AgentConfig, baseUrl: string, model: string, temperature: number): Promise<LLMClient> {
  const client = await createCompleter(cfg, baseUrl, model, temperature);
  const url = (baseUrl || cfg.ollamaBaseUrl).replace(/\/$/, "");
  const id = model || cfg.ollamaModel;
  const chat = new ChatOllama({
    baseUrl: url,
    model: id,
    temperature,
  });
  let nativeTools = false;
  try {
    const probed = await chat.bindTools([pingTool]).invoke("Call ping if you support tools. Otherwise reply with the word no.");
    nativeTools = Boolean(probed.tool_calls && probed.tool_calls.length > 0);
  } catch {
    nativeTools = false;
  }
  return { ...client, nativeTools };
}
