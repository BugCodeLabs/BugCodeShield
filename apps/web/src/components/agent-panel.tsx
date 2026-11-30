"use client";

import { api, type Finding } from "@/lib/api";
import { GhostButton } from "@/components/ui";
import Link from "next/link";
import { useEffect, useState } from "react";

type Suggestion = {
  file_path: string;
  start_line: number;
  original: string;
  suggested: string;
};

export function AgentPanel({
  finding,
  aiReady,
}: {
  finding: Finding;
  aiReady: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [why, setWhy] = useState("");
  const [edit, setEdit] = useState<Suggestion | null>(null);
  const [copied, setCopied] = useState("");

  useEffect(() => {
    setError("");
    setWhy("");
    setEdit(null);
    setCopied("");
  }, [finding.id]);

  async function suggest() {
    setError("");
    setWhy("");
    setEdit(null);
    setCopied("");
    setBusy(true);
    try {
      const res = await api.post<{
        explanation?: string;
        file_path?: string;
        start_line?: number;
        original?: string;
        suggested?: string;
        suggested_fix?: string;
      }>(`/api/v1/findings/${finding.id}/explain`);
      setWhy((res.explanation || "").trim());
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
    } catch (err) {
      setError(err instanceof Error ? err.message : "AI unavailable");
    } finally {
      setBusy(false);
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
        <GhostButton type="button" loading={busy} onClick={suggest}>
          {busy ? "Finding the exact line…" : "Suggest a solution"}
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
