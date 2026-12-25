import { loadConfig } from "./config.js";
import { connectRedis, publishEvent } from "./events.js";
import { runChat } from "./graphs/chat.js";
import { runExplain } from "./graphs/explain.js";
import { cancelQueued, enqueueRemediate, startJobs } from "./jobs.js";
import { pingOllama } from "./llm.js";
import { createAgentServer } from "./server.js";

const cfg = loadConfig();
if (cfg.token.length < 32 || cfg.token.startsWith("change-me")) {
  console.error("AGENT_TOKEN is missing, a placeholder, or shorter than 32 characters. Run ./scripts/setup.sh to generate one.");
  process.exit(1);
}

const redis = connectRedis(cfg);
const queues = startJobs(cfg, redis);

const server = createAgentServer(cfg, {
  health: async () => {
    const ollama = await pingOllama(cfg.ollamaBaseUrl, cfg.ollamaModel);
    return { status: ollama.ok ? "ok" : "degraded", service: "bugcodeshield-agent", model: cfg.ollamaModel, ollama };
  },
  explain: (req) => runExplain(cfg, redis, req),
  chat: (req) => runChat(cfg, req),
  remediate: async (req) => {
    await enqueueRemediate(queues, req);
    await publishEvent(redis, { job_id: req.job_id, type: "state", state: "PENDING", message: "Remediation queued" });
    return { job_id: req.job_id, state: "PENDING" };
  },
  cancel: async (jobId) => {
    await cancelQueued(queues, jobId);
    await publishEvent(redis, { job_id: jobId, type: "state", state: "CANCELLED", message: "Cancel requested" });
    return { job_id: jobId, state: "CANCELLED" };
  },
});

server.listen(cfg.port, cfg.host, () => {
  console.log(JSON.stringify({ msg: "agent listening", host: cfg.host, port: cfg.port, model: cfg.ollamaModel }));
});
