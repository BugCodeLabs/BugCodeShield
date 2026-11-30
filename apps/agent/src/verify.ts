import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import type { Finding } from "./schemas.js";

export type Verification = {
  verified: boolean;
  original_finding_absent: boolean | null;
  scanner_ok: boolean | null;
  build_ok: boolean | null;
  tests_ok: boolean | null;
  no_new_high_findings: boolean | null;
  changes_relevant: boolean;
  rules_not_weakened: boolean;
  notes: string[];
};

const WEAKEN = [
  /nosemgrep/i,
  /nolint/i,
  /noqa/i,
  /#nosec/i,
  /gosec:disable/i,
  /\.skip\(/,
  /it\.skip\(/,
  /describe\.skip\(/,
  /pytest\.mark\.skip/,
  /chmod\s+777/,
];

export function evaluateVerification(opts: {
  finding: Finding;
  diff: string;
  baselineBuild?: { skipped?: boolean; ok?: boolean };
  afterBuild?: { skipped?: boolean; ok?: boolean; stderr?: string };
  baselineTests?: { skipped?: boolean; ok?: boolean };
  afterTests?: { skipped?: boolean; ok?: boolean; stderr?: string };
  scannerReport?: unknown;
  scannerOk?: boolean;
}): Verification {
  const notes: string[] = [];
  const files = changedFiles(opts.diff);
  const relevant = isRelevant(opts.finding, files);
  if (!relevant) notes.push("Changed files do not include the finding path or a dependency manifest.");

  const weakened = WEAKEN.some((re) => re.test(opts.diff));
  if (weakened) notes.push("Diff disables a linter, scanner, or test.");

  const findingAbsent = findingStillPresent(opts.finding, opts.scannerReport);
  if (findingAbsent === true) notes.push("Original finding fingerprint is still present after rescan.");
  if (findingAbsent === null) notes.push("Scanner report could not confirm the finding is gone.");

  const buildOk = status(opts.baselineBuild, opts.afterBuild, notes, "build");
  const testsOk = status(opts.baselineTests, opts.afterTests, notes, "tests");

  const scannerOk = opts.scannerOk ?? (opts.scannerReport ? true : null);
  if (scannerOk === false) notes.push("Verification scanner did not complete.");

  const verified =
    findingAbsent === false &&
    relevant &&
    !weakened &&
    (buildOk === true || buildOk === null) &&
    (testsOk === true || testsOk === null) &&
    scannerOk !== false;

  if (findingAbsent !== false) notes.push("Solution is unverified until the original finding is gone.");

  return {
    verified,
    original_finding_absent: findingAbsent === null ? null : !findingAbsent,
    scanner_ok: scannerOk,
    build_ok: buildOk,
    tests_ok: testsOk,
    no_new_high_findings: null,
    changes_relevant: relevant,
    rules_not_weakened: !weakened,
    notes,
  };
}

function status(
  baseline: { skipped?: boolean; ok?: boolean } | undefined,
  after: { skipped?: boolean; ok?: boolean; stderr?: string } | undefined,
  notes: string[],
  label: string,
): boolean | null {
  if (!after || after.skipped) return null;
  if (after.ok) return true;
  if (baseline && baseline.ok === false) {
    notes.push(`${label} still failing; no new conclusion versus baseline.`);
    return null;
  }
  notes.push(`${label} failed after the patch.`);
  return false;
}

export function workspaceDiff(root: string): string {
  if (!fs.existsSync(path.join(root, ".git"))) return "";
  const result = spawnSync("git", ["-C", root, "diff", "--unified=3"], { encoding: "utf8" });
  return (result.stdout || "").slice(0, 200_000);
}

function changedFiles(diff: string): string[] {
  const files = new Set<string>();
  for (const line of diff.split(/\n/)) {
    const m = line.match(/^\+\+\+ [ab]\/(.+)$/);
    if (m) files.add(m[1]);
  }
  return [...files];
}

function isRelevant(finding: Finding, files: string[]): boolean {
  if (files.length === 0) return false;
  const target = (finding.file_path || "").replace(/^\.\//, "");
  if (target && files.some((file) => file === target || file.endsWith("/" + target) || target.endsWith(file))) {
    return true;
  }
  const manifests = ["package.json", "package-lock.json", "go.mod", "go.sum", "requirements.txt", "pyproject.toml", "pom.xml"];
  if (files.some((file) => manifests.includes(path.basename(file)))) return true;
  return false;
}

function findingStillPresent(finding: Finding, report: unknown): boolean | null {
  if (!report) return null;
  const blob = JSON.stringify(report);
  if (finding.fingerprint && blob.includes(finding.fingerprint)) return true;
  const file = finding.file_path || "";
  const rule = finding.rule_id || "";
  if (file && rule && blob.includes(file) && blob.includes(rule)) return true;
  if (file && finding.start_line && blob.includes(file) && blob.includes(String(finding.start_line))) {
    if (rule && blob.includes(rule.split(".").pop() || rule)) return true;
  }
  if (file && blob.includes(file) && rule && blob.toLowerCase().includes(rule.toLowerCase())) return true;
  return false;
}
