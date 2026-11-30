"use client";

import { api, type Finding } from "@/lib/api";
import { GhostButton } from "@/components/ui";
import Link from "next/link";
import { FormEvent, useEffect, useRef, useState } from "react";

type Suggestion = {
  file_path: string;
  start_line: number;
  original: string;
  suggested: string;
};

type ChatTurn = { role: "user" | "assistant"; content: string };

export function AgentPanel({
  finding,
  aiReady,
}: {
  finding: Finding;
  aiReady: boolean;
}) {
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [why, setWhy] = useState("");
  const [jobId, setJobId] = useState("");
  const [edit, setEdit] = useState<Suggestion | null>(null);
  const [copied, setCopied] = useState("");
  const [messages, setMessages] = useState<ChatTurn[]>([]);
  const [draft, setDraft] = useState("");
  const logEnd = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    setError("");
    setWhy("");
    setJobId("");
    setEdit(null);
    setCopied("");
    setMessages([]);
    setDraft("");
  }, [finding.id]);

  useEffect(() => {
    logEnd.current?.scrollIntoView({ block: "end" });
  }, [messages, busy]);

  function applySuggestion(res: {
    job_id?: string;
    explanation?: string;
    reply?: string;
    file_path?: string;
    start_line?: number;
    original?: string;
    suggested?: string;
  }, assistantText?: string) {
    if (res.job_id) setJobId(res.job_id);
    if (res.explanation) setWhy(res.explanation.trim());
    const original = (res.original || "").replace(/\n$/, "");
    const suggested = (res.suggested || "").replace(/\n$/, "");
    if (suggested) {
      setEdit({
        file_path: res.file_path || finding.file_path || "",
        start_line: Number(res.start_line || finding.start_line || 1),
        original,
        suggested,
      });
    }
    const reply = (assistantText || res.reply || res.explanation || "").trim();
    if (reply) {
      setMessages((prev) => [...prev, { role: "assistant", content: reply }]);
    }
  }

  async function suggest() {
    setError("");
    setCopied("");
    setBusy("suggest");
    try {
      const res = await api.post<{
        job_id?: string;
        explanation?: string;
        file_path?: string;
        start_line?: number;
        original?: string;
        suggested?: string;
      }>(`/api/v1/findings/${finding.id}/explain`);
      setMessages([]);
      applySuggestion(res, res.explanation);
    } catch (err) {
      setError(err instanceof Error ? err.message : "AI unavailable");
    } finally {
      setBusy("");
    }
  }

  async function sendChat(event: FormEvent) {
    event.preventDefault();
    const message = draft.trim();
    if (!message || busy) return;
    setError("");
    setDraft("");
    setMessages((prev) => [...prev, { role: "user", content: message }]);
    setBusy("chat");
    try {
      const res = await api.post<{
        job_id?: string;
        reply?: string;
        explanation?: string;
        file_path?: string;
        start_line?: number;
        original?: string;
        suggested?: string;
      }>(`/api/v1/findings/${finding.id}/chat`, {
        job_id: jobId,
        message,
        history: messages,
        suggestion: edit || {
          file_path: finding.file_path || "",
          start_line: finding.start_line || 0,
          original: finding.snippet || "",
          suggested: "",
        },
      });
      applySuggestion(res, res.reply || res.explanation);
    } catch (err) {
      setError(err instanceof Error ? err.message : "AI unavailable");
    } finally {
      setBusy("");
    }
  }

  function copyText(kind: "code" | "hunk") {
    if (!edit) return;
    const blob = kind === "code" ? edit.suggested : `${edit.file_path}:${edit.start_line}\n- ${edit.original}\n+ ${edit.suggested}`;
    void navigator.clipboard.writeText(blob).then(() => {
      setCopied(kind);
      window.setTimeout(() => setCopied(""), 1500);
    });
  }

  return (
    <div className="space-y-3">
      {!aiReady && (
        <p className="text-sm text-[var(--muted)]">
          Suggestions use local Mistral. They do not change your files. If Ollama is unreachable, open{" "}
          <Link className="underline" href="/app/settings">Settings</Link>.
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <GhostButton type="button" loading={busy === "suggest"} onClick={suggest}>
          {busy === "suggest" ? "Finding the exact line…" : "Suggest a solution"}
        </GhostButton>
        {edit && (
          <>
            <GhostButton type="button" onClick={() => copyText("code")}>
              {copied === "code" ? "Copied" : "Copy code"}
            </GhostButton>
            <GhostButton type="button" onClick={() => copyText("hunk")}>
              {copied === "hunk" ? "Copied" : "Copy diff"}
            </GhostButton>
          </>
        )}
      </div>
      {error && (
        <p className="text-sm text-[var(--down)]">
          {error} <Link className="underline" href="/app/settings">Open Settings</Link>
        </p>
      )}
      {why && <p className="text-sm text-[var(--muted)]">{why}</p>}
      {edit && <SuggestionCard edit={edit} />}
      {(edit || why || messages.length > 0) && (
        <div className="space-y-2 rounded-md border border-[var(--border)] p-3">
          <p className="text-xs uppercase text-[var(--muted)]">Chat to revalidate</p>
          <p className="text-xs text-[var(--muted)]">
            If this is wrong, say why or paste the correct code. The same local model will revise the edit.
          </p>
          <div className="max-h-48 space-y-2 overflow-auto text-sm">
            {messages.map((item, index) => (
              <p key={`${item.role}-${index}`} className={item.role === "user" ? "" : "text-[var(--muted)]"}>
                <span className="text-xs uppercase text-[var(--muted)]">{item.role === "user" ? "You" : "Model"} · </span>
                {item.content}
              </p>
            ))}
            {busy === "chat" && <p className="text-xs text-[var(--muted)]">Revising…</p>}
            <div ref={logEnd} />
          </div>
          <form className="space-y-2" onSubmit={sendChat}>
            <textarea
              className="h-20 w-full rounded-md border border-[var(--border)] bg-[#0b1220] px-3 py-2 text-sm outline-none focus:border-[var(--accent)]"
              placeholder="This suggestion is wrong because… paste the correct line here"
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
            />
            <GhostButton type="submit" loading={busy === "chat"} disabled={!draft.trim()}>
              {busy === "chat" ? "Sending…" : "Send"}
            </GhostButton>
          </form>
        </div>
      )}
    </div>
  );
}

function SuggestionCard({ edit }: { edit: Suggestion }) {
  const oldLines = edit.original.split("\n");
  const newLines = edit.suggested.split("\n");
  return (
    <div className="overflow-hidden rounded-md border border-[var(--border)] bg-[#0b1220] font-mono text-xs">
      <div className="flex items-center justify-between border-b border-[var(--border)] px-3 py-2 text-[11px] uppercase tracking-wide text-[var(--muted)]">
        <span>{edit.file_path}:{edit.start_line}</span>
        <span>Suggested edit</span>
      </div>
      <pre className="overflow-auto">
        {oldLines.map((line, index) => (
          <div key={`old-${index}`} className="flex bg-[#3f1d22] text-[#fda4af]">
            <span className="w-10 shrink-0 pr-2 text-right text-[10px] text-[#fb7185]">{edit.start_line + index}</span>
            <span className="w-4 shrink-0">-</span>
            <span className="whitespace-pre-wrap">{line || " "}</span>
          </div>
        ))}
        {newLines.map((line, index) => (
          <div key={`new-${index}`} className="flex bg-[#143262] text-[#86efac]">
            <span className="w-10 shrink-0 pr-2 text-right text-[10px] text-[#4ade80]">{edit.start_line + index}</span>
            <span className="w-4 shrink-0">+</span>
            <span className="whitespace-pre-wrap">{line || " "}</span>
          </div>
        ))}
      </pre>
    </div>
  );
}
