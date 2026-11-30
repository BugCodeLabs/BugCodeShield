export type AgentAction =
  | { kind: "tool"; tool: string; input: Record<string, unknown> }
  | { kind: "done"; payload: Record<string, unknown> };

export function extractJSON(raw: string): unknown {
  const text = String(raw || "").trim();
  const fence = text.match(/```(?:json)?\s*([\s\S]*?)```/i);
  const candidate = fence ? fence[1].trim() : text;
  const start = candidate.indexOf("{");
  const end = candidate.lastIndexOf("}");
  if (start < 0 || end <= start) {
    throw new Error("model did not return JSON");
  }
  return JSON.parse(candidate.slice(start, end + 1));
}

export function parseAction(raw: string): AgentAction {
  const parsed = extractJSON(raw) as Record<string, unknown>;
  if (!parsed || typeof parsed !== "object") {
    throw new Error("model did not return a JSON object");
  }
  if (parsed.done === true || parsed.final === true) {
    const payload = (parsed.output && typeof parsed.output === "object" ? parsed.output : parsed) as Record<string, unknown>;
    return { kind: "done", payload };
  }
  const tool = String(parsed.tool || parsed.action || "").trim();
  if (!tool) {
    throw new Error("JSON is missing tool or done=true");
  }
  const input =
    parsed.input && typeof parsed.input === "object"
      ? (parsed.input as Record<string, unknown>)
      : parsed.arguments && typeof parsed.arguments === "object"
        ? (parsed.arguments as Record<string, unknown>)
        : {};
  return { kind: "tool", tool, input };
}

export function toolCatalog(names: string[]): string {
  return names.map((name) => `- ${name}`).join("\n");
}
