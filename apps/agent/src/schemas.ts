import { z } from "zod";

export const findingSchema = z.object({
  id: z.string(),
  scan_id: z.string(),
  project_id: z.string(),
  scanner: z.string(),
  rule_id: z.string(),
  title: z.string(),
  description: z.string().default(""),
  severity: z.string(),
  category: z.string().optional().default(""),
  file_path: z.string().nullable().optional(),
  start_line: z.number().nullable().optional(),
  end_line: z.number().nullable().optional(),
  snippet: z.string().nullable().optional(),
  fingerprint: z.string().optional().default(""),
  cwe: z.string().nullable().optional(),
  cve: z.string().nullable().optional(),
  remediation: z.string().nullable().optional(),
});

export const jobIdSchema = z.uuid();

export const jobRequestSchema = z.object({
  job_id: jobIdSchema,
  workspace: z.string().min(1),
  host_workspace: z.string().min(1),
  finding: findingSchema,
  scanners: z.array(z.string()).default([]),
  model: z.string().default("mistral:latest"),
  ollama_base_url: z.string().default(""),
  max_steps: z.number().int().min(1).max(40).default(20),
  max_retries: z.number().int().min(0).max(8).default(3),
  temperature: z.number().min(0).max(1).default(0),
});

export const chatMessageSchema = z.object({
  role: z.enum(["user", "assistant"]),
  content: z.string().min(1).max(8000),
});

export const chatRequestSchema = jobRequestSchema.extend({
  message: z.string().min(1).max(8000),
  history: z.array(chatMessageSchema).max(20).default([]),
  suggestion: z
    .object({
      file_path: z.string().optional().default(""),
      start_line: z.number().int().optional().default(0),
      original: z.string().optional().default(""),
      suggested: z.string().optional().default(""),
    })
    .optional(),
});

export const listFilesInput = z.object({
  path: z.string().default("."),
  max_entries: z.number().int().min(1).max(500).default(200),
});

export const readFileInput = z.object({
  path: z.string().min(1),
  start_line: z.number().int().min(1).optional(),
  end_line: z.number().int().min(1).optional(),
});

export const searchCodeInput = z.object({
  query: z.string().min(1).max(200),
  path: z.string().default("."),
  max_matches: z.number().int().min(1).max(50).default(20),
});

export const inspectDependenciesInput = z.object({
  path: z.string().default("."),
});

export const generatePatchInput = z.object({
  diff: z.string().min(1),
});

export const applyPatchInput = z.object({
  diff: z.string().min(1).optional(),
});

export const updateDependencyInput = z.object({
  manifest: z.string().min(1),
  package: z.string().min(1).max(200),
  version: z.string().min(1).max(80),
});

export const runScannerInput = z.object({
  scanner: z.string().min(1).optional(),
});

export type Finding = z.infer<typeof findingSchema>;
export type JobRequest = z.infer<typeof jobRequestSchema>;
export type ChatRequest = z.infer<typeof chatRequestSchema>;
