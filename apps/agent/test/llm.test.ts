import assert from "node:assert/strict";
import { test } from "node:test";
import { pingOllama } from "../src/llm.ts";

test("pingOllama reports unreachable hosts", async () => {
  const result = await pingOllama("http://127.0.0.1:9", "mistral:latest");
  assert.equal(result.ok, false);
  assert.ok(result.error);
});
