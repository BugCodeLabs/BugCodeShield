"use client";

import { api, type Finding } from "@/lib/api";
import { GhostButton } from "@/components/ui";
import Link from "next/link";
import { useEffect, useState } from "react";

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
  const [suggestion, setSuggestion] = useState("");
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    setError("");
    setWhy("");
    setSuggestion("");
    setCopied(false);
  }, [finding.id]);

  async function suggest() {
    setError("");
    setWhy("");
    setSuggestion("");
    setCopied(false);
    setBusy(true);
    try {
      const res = await api.post<{
        explanation?: string;
        suggested_fix?: string;
        remediation_strategy?: string;
      }>(`/api/v1/findings/${finding.id}/explain`);
      setWhy((res.explanation || "").trim());
      setSuggestion((res.suggested_fix || res.remediation_strategy || "").trim());
    } catch (err) {
      setError(err instanceof Error ? err.message : "AI unavailable");
    } finally {
      setBusy(false);
    }
  }

  function copySuggestion() {
    const blob = [why, suggestion].filter(Boolean).join("\n\n");
    if (!blob) return;
    void navigator.clipboard.writeText(blob).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    });
  }

  return (
    <div className="space-y-3">
      {!aiReady && (
        <p className="text-sm text-[var(--muted)]">
          Local Mistral via Ollama suggests a fix. It does not change your files. If Ollama is unreachable, open{" "}
          <Link className="underline" href="/app/settings">Settings</Link>.
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <GhostButton type="button" loading={busy} onClick={suggest}>
          {busy ? "Asking AI…" : "Suggest a solution"}
        </GhostButton>
        {suggestion && (
          <GhostButton type="button" onClick={copySuggestion}>
            {copied ? "Copied" : "Copy suggestion"}
          </GhostButton>
        )}
      </div>
      {error && (
        <p className="text-sm text-[var(--down)]">
          {error} <Link className="underline" href="/app/settings">Open Settings</Link>
        </p>
      )}
      {why && <p className="text-sm text-[var(--muted)]">{why}</p>}
      {suggestion && (
        <div>
          <p className="text-xs uppercase text-[var(--muted)]">Suggested fix</p>
          <pre className="mt-1 whitespace-pre-wrap text-sm">{suggestion}</pre>
        </div>
      )}
    </div>
  );
}
