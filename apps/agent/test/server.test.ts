import assert from "node:assert/strict";
import type { AddressInfo } from "node:net";
import { after, before, test } from "node:test";
import { loadConfig } from "../src/config.ts";
import { createAgentServer } from "../src/server.ts";

const TOKEN = "t".repeat(64);
const JOB = "0b9f7f0e-7a55-4b0b-9a53-3a3f5b0a1c11";
const calls: string[] = [];
const cfg = { ...loadConfig(), token: TOKEN, workspaceRoot: "/agent", hostWorkspaceRoot: "/host/agent" };
const record = (name: string) => async () => {
  calls.push(name);
  return { ok: true };
};
const server = createAgentServer(cfg, {
  health: async () => ({ status: "ok" }),
  explain: record("explain"),
  chat: record("chat"),
  remediate: record("remediate"),
  cancel: record("cancel"),
});
let base = "";

before(async () => {
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});
after(() => server.close());

const job = (over: Record<string, unknown> = {}) => ({
  job_id: JOB,
  workspace: `/agent/${JOB}/workspace`,
  host_workspace: `/host/agent/${JOB}/workspace`,
  finding: { id: "f", scan_id: "s", project_id: "p", scanner: "semgrep", rule_id: "r", title: "t", severity: "high" },
  ...over,
});
const post = (path: string, body: unknown, token: string | null = TOKEN) =>
  fetch(base + path, {
    method: "POST",
    headers: token === null ? {} : { authorization: `Bearer ${token}` },
    body: typeof body === "string" ? body : JSON.stringify(body),
  });

test("health needs no token", async () => {
  assert.equal((await fetch(`${base}/health`)).status, 200);
});

test("job routes refuse a missing or wrong token", async () => {
  calls.length = 0;
  for (const path of ["/v1/explain", "/v1/chat", "/v1/remediate", `/v1/jobs/${JOB}/cancel`]) {
    assert.equal((await post(path, job(), null)).status, 401);
    assert.equal((await post(path, job(), "wrong")).status, 401);
    assert.equal((await post(path, job(), "")).status, 401);
  }
  assert.deepEqual(calls, []);
});

test("accepts a job that uses its own folders", async () => {
  calls.length = 0;
  assert.equal((await post("/v1/explain", job())).status, 200);
  assert.equal((await post("/v1/remediate", job())).status, 202);
  assert.equal((await post(`/v1/jobs/${JOB}/cancel`, {})).status, 200);
  assert.deepEqual(calls, ["explain", "remediate", "cancel"]);
});

test("refuses folders that do not belong to the job", async () => {
  calls.length = 0;
  for (const over of [{ host_workspace: "/" }, { workspace: "/etc" }, { job_id: "../../etc" }, { host_workspace: `/host/agent/${JOB}/workspace/../../..` }]) {
    assert.equal((await post("/v1/remediate", job(over))).status, 400);
  }
  assert.deepEqual(calls, []);
});

test("refuses invalid and oversized bodies", async () => {
  assert.equal((await post("/v1/explain", "{")).status, 400);
  assert.equal((await post("/v1/explain", "x".repeat(2_100_000))).status, 413);
});
