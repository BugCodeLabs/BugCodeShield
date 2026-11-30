import assert from "node:assert/strict";
import { test } from "node:test";
import { parseAction } from "../src/parse-action.ts";

test("parses tool JSON", () => {
  const action = parseAction('{"tool":"read_file","input":{"path":"app.js"}}');
  assert.equal(action.kind, "tool");
  if (action.kind === "tool") {
    assert.equal(action.tool, "read_file");
    assert.equal(action.input.path, "app.js");
  }
});

test("parses fenced done payload", () => {
  const action = parseAction("```json\n{\"done\":true,\"explanation\":\"eval is unsafe\"}\n```");
  assert.equal(action.kind, "done");
  if (action.kind === "done") {
    assert.equal(action.payload.explanation, "eval is unsafe");
  }
});

test("rejects non JSON", () => {
  assert.throws(() => parseAction("sure, I will help"));
});
