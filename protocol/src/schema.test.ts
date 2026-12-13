import { expect, it } from "vitest";
import { toJSONSchema } from "zod";
import { clientMessageSchema, pairRequestSchema, serverMessageSchema } from "./index.ts";

it("exports strict client and server unions for client code generation", () => {
  for (const contract of [clientMessageSchema, serverMessageSchema, pairRequestSchema]) {
    expect(toJSONSchema(contract, { target: "draft-2020-12", io: "input" })).toMatchObject({
      $schema: "https://json-schema.org/draft/2020-12/schema",
    });
  }
  expect(clientMessageSchema.safeParse({ type: "send", text: "no id" }).success).toBe(false);
  expect(clientMessageSchema.safeParse({ type: "send", id: "utf8", text: "你好🐈" }).success).toBe(true);
  expect(clientMessageSchema.safeParse({ type: "send", id: "bad", text: "\ud800" }).success).toBe(false);
  expect(clientMessageSchema.safeParse({ type: "hello", lastSeq: -1 }).success).toBe(false);
  expect(clientMessageSchema.safeParse({ type: "send", id: "send", text: "你好", provider: "other" }).success).toBe(false);
  expect(serverMessageSchema.safeParse({
    type: "event", kind: "models.key.changed", seq: 16, at: 0, provider: "deepseek",
    key: { isSet: true, last4: "a1b2", setAt: 0, lastVerification: "valid", apiKey: "unexpected" },
  }).success).toBe(false);
  expect(serverMessageSchema.safeParse({
    type: "event", kind: "message.failed", seq: 15, at: 0, sessionId: "session", messageId: "reply", text: "", reason: "重启中断",
  }).success).toBe(true);
});
