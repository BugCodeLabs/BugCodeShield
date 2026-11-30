import { Redis } from "ioredis";
import type { AgentConfig } from "./config.js";

export const AGENT_CHANNEL = "bugcodeshield:agent-events";

export type AgentEvent = {
  job_id: string;
  type: "state" | "log" | "result";
  state?: string;
  level?: string;
  message: string;
  payload?: Record<string, unknown>;
  ts?: string;
};

export function connectRedis(cfg: AgentConfig): Redis {
  if (cfg.redisUrl) {
    return new Redis(cfg.redisUrl, { maxRetriesPerRequest: null });
  }
  return new Redis({
    host: cfg.redisHost,
    port: cfg.redisPort,
    password: cfg.redisPassword || undefined,
    maxRetriesPerRequest: null,
  });
}

export async function publishEvent(redis: Redis, event: AgentEvent): Promise<void> {
  const body = { ...event, ts: event.ts || new Date().toISOString() };
  try {
    await redis.publish(AGENT_CHANNEL, JSON.stringify(body));
  } catch {
    /* live UI is best-effort; job result is still returned over HTTP */
  }
}

export function logTool(redis: Redis, jobId: string, state: string, tool: string, ok: boolean, detail: string): Promise<void> {
  return publishEvent(redis, {
    job_id: jobId,
    type: "log",
    state,
    level: ok ? "info" : "error",
    message: `${tool}: ${detail}`,
    payload: { tool, ok },
  });
}
