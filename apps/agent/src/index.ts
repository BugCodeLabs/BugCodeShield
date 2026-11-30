import { createServer } from "node:http";
import { loadConfig } from "./config.js";
import { connectRedis, publishEvent } from "./events.js";
import { pingOllama } from "./llm.js";
import { chatRequestSchema, jobRequestSchema } from "./schemas.js";
import { runExplain } from "./graphs/explain.js";
import { runChat } from "./graphs/chat.js";
import { cancelQueued, enqueueRemediate, startJobs } from "./jobs.js";

const cfg = loadConfig();
const redis = connectRedis(cfg);
const queues = startJobs(cfg, redis);

function readBody(req: import("node:http").IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    req.on("data", (chunk) => {
      chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk));
      if (chunks.reduce((n, c) => n + c.length, 0) > 2_000_000) {
        reject(new Error("body too large"));
      }
    });
    req.on("end", () => resolve(Buffer.concat(chunks).toString("utf8")));
    req.on("error", reject);
  });
}

function send(res: import("node:http").ServerResponse, status: number, body: unknown) {
  res.writeHead(status, { "content-type": "application/json" });
  res.end(JSON.stringify(body));
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url || "/", "http://agent.local");
  try {
    if (req.method === "GET" && url.pathname === "/health") {
      const ollama = await pingOllama(cfg.ollamaBaseUrl, cfg.ollamaModel);
      send(res, 200, {
        status: ollama.ok ? "ok" : "degraded",
        service: "bugcodeshield-agent",
        model: cfg.ollamaModel,
        ollama,
      });
      return;
    }
    if (req.method === "POST" && url.pathname === "/v1/explain") {
      const reqBody = jobRequestSchema.parse(JSON.parse(await readBody(req)));
      const result = await runExplain(cfg, redis, reqBody);
      send(res, 200, result);
      return;
    }
    if (req.method === "POST" && url.pathname === "/v1/chat") {
      const reqBody = chatRequestSchema.parse(JSON.parse(await readBody(req)));
      const result = await runChat(cfg, reqBody);
      send(res, 200, result);
      return;
    }
    if (req.method === "POST" && url.pathname === "/v1/remediate") {
      const reqBody = jobRequestSchema.parse(JSON.parse(await readBody(req)));
      await enqueueRemediate(queues, reqBody);
      await publishEvent(redis, { job_id: reqBody.job_id, type: "state", state: "PENDING", message: "Remediation queued" });
      send(res, 202, { job_id: reqBody.job_id, state: "PENDING" });
      return;
    }
    const cancel = url.pathname.match(/^\/v1\/jobs\/([^/]+)\/cancel$/);
    if (req.method === "POST" && cancel) {
      await cancelQueued(queues, cancel[1]);
      await publishEvent(redis, { job_id: cancel[1], type: "state", state: "CANCELLED", message: "Cancel requested" });
      send(res, 200, { job_id: cancel[1], state: "CANCELLED" });
      return;
    }
    send(res, 404, { error: "not found" });
  } catch (err) {
    const message = err instanceof Error ? err.message : "agent error";
    send(res, 400, { error: message });
  }
});

server.listen(cfg.port, "0.0.0.0", () => {
  console.log(JSON.stringify({ msg: "agent listening", port: cfg.port, model: cfg.ollamaModel }));
});
