import type { AgentConfig } from "../config.js";
import { createCompleter } from "../llm.js";
import { extractJSON } from "../parse-action.js";
import type { ChatRequest } from "../schemas.js";

export function parseChatResult(raw: string): {
  reply: string;
  explanation?: string;
  file_path?: string;
  start_line?: number;
  original?: string;
  suggested?: string;
} {
  try {
    const parsed = extractJSON(raw) as Record<string, unknown>;
    return {
      reply: String(parsed.reply || parsed.explanation || "").trim(),
      explanation: parsed.explanation ? String(parsed.explanation) : undefined,
      file_path: parsed.file_path ? String(parsed.file_path) : undefined,
      start_line: typeof parsed.start_line === "number" ? parsed.start_line : undefined,
      original: parsed.original != null ? String(parsed.original) : undefined,
      suggested:
        parsed.suggested != null
          ? String(parsed.suggested)
          : parsed.suggested_fix != null
            ? String(parsed.suggested_fix)
            : undefined,
    };
  } catch {
    return { reply: String(raw || "").trim() };
  }
}

export async function runChat(cfg: AgentConfig, req: ChatRequest) {
  const llm = await createCompleter(cfg, req.ollama_base_url, req.model, req.temperature);
  const current = req.suggestion || { file_path: "", start_line: 0, original: "", suggested: "" };
  const history = (req.history || [])
    .slice(-12)
    .map((item) => `${item.role}: ${item.content}`)
    .join("\n");
  const raw = await llm.complete(
    "You are BugCode Shield. The user is reviewing a suggested edit for one scanner finding. If they say the suggestion is wrong, correct it. If they paste a valid fix, use their code as `suggested` with the same indentation. Never apply files. Never write exploit payloads. Reply with JSON only.",
    `Finding:
${JSON.stringify(req.finding, null, 2)}

Current suggested edit:
file: ${current.file_path || req.finding.file_path || "(unknown)"}
line: ${current.start_line || req.finding.start_line || 0}
original:
${current.original || req.finding.snippet || ""}
suggested:
${current.suggested || ""}

Earlier chat:
${history || "(none)"}

User:
${req.message}

Return JSON:
{"done":true,"reply":"short reply to the user","explanation":"one sentence","file_path":"...","start_line":1,"original":"current lines","suggested":"corrected replacement only"}`,
  );
  const parsed = parseChatResult(raw);
  const suggested = (parsed.suggested || current.suggested || "").trim();
  const original = (parsed.original || current.original || "").trimEnd();
  const filePath = parsed.file_path || current.file_path || req.finding.file_path || "";
  const startLine = current.start_line || req.finding.start_line || parsed.start_line || 0;
  const explanation = (parsed.explanation || parsed.reply || "").trim();
  const reply = parsed.reply || explanation || "Updated the suggestion from your note.";
  return {
    source: "ollama",
    model: llm.model,
    reply,
    explanation,
    file_path: filePath,
    start_line: startLine,
    end_line: startLine,
    original,
    suggested,
    suggested_fix: suggested ? `${filePath}:${startLine}\n${original}\n${suggested}` : "",
  };
}
