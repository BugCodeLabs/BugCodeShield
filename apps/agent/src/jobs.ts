import { Queue, Worker, type Job } from "bullmq";
import type { Redis } from "ioredis";
import type { AgentConfig } from "./config.js";
import { jobRequestSchema, type JobRequest } from "./schemas.js";
import { publishEvent } from "./events.js";
import { runRemediate, cancelJob } from "./graphs/remediate.js";
import { connectRedis } from "./events.js";

const QUEUE = "bugcodeshield-agent-remediate";

export type AgentQueues = {
  queue: Queue;
  worker: Worker;
};

export function startJobs(cfg: AgentConfig, redis: Redis): AgentQueues {
  const connection = connectRedis(cfg);
  const queue = new Queue(QUEUE, { connection });
  const worker = new Worker(
    QUEUE,
    async (job: Job) => {
      const req = jobRequestSchema.parse(job.data);
      try {
        await runRemediate(cfg, redis, req);
      } catch (err) {
        const message = err instanceof Error ? err.message : "remediation failed";
        await publishEvent(redis, { job_id: req.job_id, type: "state", state: "FAILED", message });
        await publishEvent(redis, { job_id: req.job_id, type: "result", state: "FAILED", message, payload: { error: message } });
        throw err;
      }
    },
    { connection, concurrency: 1 },
  );
  worker.on("failed", (job, err) => {
    console.error("remediate job failed", job?.id, err.message);
  });
  return { queue, worker };
}

export async function enqueueRemediate(queues: AgentQueues, req: JobRequest) {
  await queues.queue.add("remediate", req, {
    jobId: req.job_id,
    attempts: 1,
    removeOnComplete: 50,
    removeOnFail: 50,
  });
}

export async function cancelQueued(queues: AgentQueues, jobId: string) {
  cancelJob(jobId);
  const job = await queues.queue.getJob(jobId);
  if (job) {
    try {
      await job.remove();
    } catch {
      /* already running */
    }
  }
}
