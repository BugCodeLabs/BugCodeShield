import assert from "node:assert/strict";
import { test } from "node:test";
import { parseChatResult } from "../src/graphs/chat.ts";

test("chat result reads a corrected code suggestion from JSON", () => {
  const parsed = parseChatResult(`{"done":true,"reply":"You are right, encode the href.","file_path":"onboarding.hbs","start_line":58,"original":"<a href='{{invitationLink}}'>","suggested":"<a href=\\"{{invitationLink}}\\">"}`);
  assert.equal(parsed.reply.includes("encode"), true);
  assert.equal(parsed.file_path, "onboarding.hbs");
  assert.equal(parsed.start_line, 58);
  assert.equal(parsed.suggested, '<a href="{{invitationLink}}">');
});

test("chat result falls back to plain text when JSON is missing", () => {
  const parsed = parseChatResult("The href should be encoded.");
  assert.equal(parsed.reply, "The href should be encoded.");
  assert.equal(parsed.suggested, undefined);
});
