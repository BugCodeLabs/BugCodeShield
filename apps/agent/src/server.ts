import { createHash, timingSafeEqual } from "node:crypto";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import path from "node:path";
import { z } from "zod";
import type { AgentConfig } from "./config.js";
import { chatRequestSchema, jobIdSchema, jobRequestSchema, type ChatRequest, type JobRequest } from "./schemas.js";

const MAX_BODY_BYTES = 2_000_000;

export type AgentHandlers = {
  health: () => Promise<unknown>;
  explain: (req: JobRequest) => Promise<unknown>;
  chat: (req: ChatRequest) => Promise<unknown>;
  remediate: (req: JobRequest) => Promise<unknown>;
  cancel: (jobId: string) => Promise<unknown>;
};

class HttpError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

export function isAuthorized(header: string | undefined, token: string): boolean {
  if (!token || !header?.startsWith("Bearer ")) return false;
  const digest = (value: string) => createHash("sha256").update(value).digest();
  return timingSafeEqual(digest(header.slice("Bearer ".length)), digest(token));
}

/**
 * host_workspace becomes a Docker bind mount, so a caller must not be able to
 * choose it. Both paths have to be the folder that belongs to the job.
 */
export function assertJobPaths(cfg: AgentConfig, req: JobRequest): void {
  const expected: [string, string][] = [
    [cfg.workspaceRoot, req.workspace],
    [cfg.hostWorkspaceRoot, req.host_workspace],
  ];
  for (const [root, actual] of expected) {
    if (root && path.resolve(actual) !== path.resolve(root, req.job_id, "workspace")) {
      throw new HttpError(400, "workspace does not belong to this job");
    }
  }
}

async function readJson(req: IncomingMessage): Promise<unknown> {
  const chunks: Buffer[] = [];
  let size = 0;
  for await (const chunk of req) {
    size += (chunk as Buffer).length;
    if (size > MAX_BODY_BYTES) throw new HttpError(413, "body too large");
    chunks.push(chunk as Buffer);
  }
  try {
    return JSON.parse(Buffer.concat(chunks).toString("utf8"));
  } catch {
    throw new HttpError(400, "invalid JSON body");
  }
}

function send(res: ServerResponse, status: number, body: unknown) {
  res.writeHead(status, { "content-type": "application/json", "x-content-type-options": "nosniff" });
  res.end(JSON.stringify(body));
}

export function createAgentServer(cfg: AgentConfig, handlers: AgentHandlers): Server {
  return createServer(async (req, res) => {
    try {
      const { pathname } = new URL(req.url || "/", "http://agent.local");
      if (req.method === "GET" && pathname === "/health") {
        send(res, 200, await handlers.health());
        return;
      }
      if (!isAuthorized(req.headers.authorization, cfg.token)) {
        throw new HttpError(401, "unauthorized");
      }
      if (req.method !== "POST") throw new HttpError(404, "not found");

      if (pathname === "/v1/explain" || pathname === "/v1/remediate") {
        const body = jobRequestSchema.parse(await readJson(req));
        assertJobPaths(cfg, body);
        if (pathname === "/v1/explain") send(res, 200, await handlers.explain(body));
        else send(res, 202, await handlers.remediate(body));
        return;
      }
      if (pathname === "/v1/chat") {
        const body = chatRequestSchema.parse(await readJson(req));
        assertJobPaths(cfg, body);
        send(res, 200, await handlers.chat(body));
        return;
      }
      const cancel = pathname.match(/^\/v1\/jobs\/([^/]+)\/cancel$/);
      if (cancel) {
        send(res, 200, await handlers.cancel(jobIdSchema.parse(cancel[1])));
        return;
      }
      throw new HttpError(404, "not found");
    } catch (err) {
      if (err instanceof z.ZodError) {
        const issue = err.issues[0];
        send(res, 400, { error: `invalid request: ${issue?.path.join(".") || "body"}: ${issue?.message || "invalid"}` });
        return;
      }
      send(res, err instanceof HttpError ? err.status : 500, { error: err instanceof Error ? err.message : "agent error" });
    }
  });
}
