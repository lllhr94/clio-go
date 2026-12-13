import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { afterEach, expect, it, vi } from "vitest";
import type { Command } from "@clio/protocol";
import { Fixture } from "./fixtures.ts";
import type { Client } from "./fixtures.ts";

let fixture: Fixture | undefined;

async function setup(options?: ConstructorParameters<typeof Fixture>[0]): Promise<Fixture> {
  fixture = new Fixture(options);
  fixture.store.promote();
  await fixture.start();
  return fixture;
}

afterEach(async () => {
  await fixture?.close();
  fixture = undefined;
});

function testKey(): string {
  return "sk-" + randomUUID().replaceAll("-", "");
}

function command(client: Client, value: Command) {
  const after = client.frames.length;
  client.send(value);
  return client.frame("receipt", ({ id }) => id === value.id, after);
}

async function list(client: Client) {
  const after = client.frames.length;
  client.send({ type: "models.list" });
  return client.frame("models.list", undefined, after);
}

function answer(): Response {
  const parts = [
    { delta: { role: "assistant", content: "hello" }, finish_reason: null },
    { delta: {}, finish_reason: "stop" },
  ];
  const frames = parts.map((choice) => "data: " + JSON.stringify({
    id: "reply", created: 1, model: "deepseek-flash", choices: [{ index: 0, ...choice }],
  }) + "\n\n");
  return new Response(frames.join("") + "data: [DONE]\n\n", { headers: { "content-type": "text/event-stream" } });
}

it("validates identical in-flight key writes once and rejects a conflicting command ID", async () => {
  const apiKey = testKey();
  const gate = Promise.withResolvers<Response>();
  const transport = vi.fn<typeof fetch>((_url, init) => {
    init?.signal?.addEventListener("abort", () => gate.reject(new Error("test request aborted")), { once: true });
    return gate.promise;
  });
  const f = await setup({ deepSeekTransport: transport });
  const first = await f.client(await f.enroll());
  const second = await f.client(await f.enroll());
  await Promise.all([first.hello(), second.hello()]);

  const set = { type: "models.setKey", id: "set", provider: "deepseek", apiKey } as const;
  first.send(set);
  second.send(set);
  expect(await command(first, { ...set, apiKey: testKey() })).toMatchObject({ reason: "id_conflict" });
  expect(f.store.encryptedModelKey()).toBeUndefined();
  expect(f.store.receipt("set")).toBeUndefined();
  expect(transport).toHaveBeenCalledTimes(1);
  const [url, init] = transport.mock.calls[0]!;
  expect(String(url)).toBe("https://api.deepseek.com/models");
  expect(init).toMatchObject({ method: "GET", redirect: "error" });
  expect(new Headers(init?.headers).get("authorization")).toBe(`Bearer ${apiKey}`);
  expect(init).toHaveProperty("dispatcher");

  gate.resolve(new Response(null, { status: 200 }));
  const accepted = await first.frame("receipt", ({ status }) => status === "accepted");
  expect(await second.frame("receipt")).toEqual({ ...accepted, status: "duplicate" });
  expect(await first.frame("event")).toMatchObject({
    kind: "models.key.changed", provider: "deepseek",
    key: { isSet: true, last4: apiKey.slice(-4), setAt: f.clock.now, lastVerification: "valid" },
  });
  expect(transport).toHaveBeenCalledTimes(1);
  expect(f.store.eventsAfter(0, 10)).toHaveLength(1);
  for (const client of [first, second]) {
    await list(client);
    expect(client.rawFrames.join("\n")).not.toContain(apiKey);
  }
  expect(readFileSync(f.filename + "-wal").includes(apiKey)).toBe(false);
});

it("rejects redacted keys locally and never stores rejected upstream credentials", async () => {
  const invalid = testKey();
  const transport = vi.fn<typeof fetch>(async () => new Response(invalid, { status: 401 }));
  const f = await setup({ deepSeekTransport: transport });
  const client = await f.client(await f.enroll());
  await client.hello();

  const set = { type: "models.setKey", id: "set", provider: "deepseek", apiKey: invalid } as const;
  for (const [index, masked] of ["*****a1b2", "••••a1b2", "sk-…a1b2", "sk-xxxxxxxxxxxxxxxxa1b2", "a1b2"].entries()) {
    expect(await command(client, { ...set, id: `masked-${index}`, apiKey: masked })).toMatchObject({
      status: "rejected", reason: "invalid_api_key",
    });
  }
  expect(transport).not.toHaveBeenCalled();
  expect(await command(client, { ...set, id: "unsupported", provider: "codex" })).toMatchObject({ reason: "key_not_supported" });

  const rejected = await command(client, set);
  expect(rejected).toMatchObject({ status: "rejected", reason: "key_rejected" });
  expect(await command(client, set)).toEqual(rejected);
  expect(transport).toHaveBeenCalledTimes(1);
  expect(f.store.encryptedModelKey()).toBeUndefined();
  expect(f.store.eventsAfter(0, 10)).toEqual([]);
  expect((await list(client)).providers[0]).toMatchObject({
    key: { isSet: false, last4: null, setAt: null, lastVerification: null },
  });
  expect(client.rawFrames.join("\n")).not.toContain(invalid);
  expect(readFileSync(f.filename + "-wal").includes(invalid)).toBe(false);
});

it("fences a pending key validation when the node epoch changes", async () => {
  const gate = Promise.withResolvers<Response>();
  const transport = vi.fn<typeof fetch>((_url, init) => {
    init?.signal?.addEventListener("abort", () => gate.reject(new Error("test request aborted")), { once: true });
    return gate.promise;
  });
  const f = await setup({ deepSeekTransport: transport });
  const device = await f.enroll();
  const client = await f.client(device);
  await client.hello();
  const set = { type: "models.setKey", id: "before-promotion", provider: "deepseek", apiKey: testKey() } as const;
  client.send(set);
  await expect.poll(() => transport.mock.calls.length).toBe(1);
  const primary = f.store.node();
  expect(f.service?.promote()).toMatchObject({ role: "primary", epoch: primary.epoch + 1 });
  gate.resolve(new Response(null, { status: 200 }));

  const returning = await f.client(device);
  await returning.hello();
  expect(await command(returning, set)).toMatchObject({ status: "rejected", reason: "not_primary" });
  expect(f.store.encryptedModelKey()).toBeUndefined();
  expect(f.store.eventsAfter(0, 10)).toEqual([]);
});

it("restores the encrypted key after a restart, preserves it on failed rotation and falls back after removal", async () => {
  const legacyKey = testKey();
  const apiKey = testKey();
  const invalid = testKey();
  const chatKeys: string[] = [];
  const transport: typeof fetch = async (url, init) => {
    const header = new Headers(init?.headers).get("authorization") ?? "";
    if (String(url).endsWith("/models")) return new Response(null, { status: header === `Bearer ${invalid}` ? 403 : 200 });
    chatKeys.push(header);
    return answer();
  };
  const f = await setup({ legacyKey, deepSeekTransport: transport });
  const device = await f.enroll();
  const client = await f.client(device);
  await client.hello();
  expect((await list(client)).providers[0]).toMatchObject({
    key: { isSet: true, last4: legacyKey.slice(-4), setAt: null, lastVerification: null },
  });
  const set = { type: "models.setKey", id: "stored", provider: "deepseek", apiKey } as const;
  const receipt = await command(client, set);
  expect(receipt.status).toBe("accepted");
  expect(await command(client, { ...set, id: "rejected", apiKey: invalid })).toMatchObject({ reason: "key_rejected" });
  await f.restart();

  const returning = await f.client(device);
  await returning.hello();
  expect(await command(returning, set)).toEqual({ ...receipt, status: "duplicate" });
  expect((await list(returning)).providers[0]).toMatchObject({ key: { last4: apiKey.slice(-4), lastVerification: "valid" } });
  const stored = await command(returning, { type: "send", id: "use-stored", text: "hello" });
  await returning.frame("event", (event) => event.kind === "message.completed" && event.messageId === stored.messageId);
  expect(chatKeys[0]).toBe(`Bearer ${apiKey}`);

  expect(await command(returning, { type: "models.removeKey", id: "remove", provider: "deepseek" }))
    .toMatchObject({ status: "accepted" });
  expect((await list(returning)).providers[0]).toMatchObject({ key: { last4: legacyKey.slice(-4), setAt: null } });
  expect(f.store.encryptedModelKey()).toBeUndefined();
  const fallback = await command(returning, { type: "send", id: "use-legacy", text: "hello" });
  await returning.frame("event", (event) => event.kind === "message.completed" && event.messageId === fallback.messageId);
  expect(chatKeys.at(-1)).toBe(`Bearer ${legacyKey}`);
  const wire = [...client.rawFrames, ...returning.rawFrames].join("\n");
  for (const key of [legacyKey, apiKey, invalid]) {
    expect(wire).not.toContain(key);
    expect(readFileSync(f.filename).includes(key)).toBe(false);
    expect(readFileSync(f.filename + "-wal").includes(key)).toBe(false);
  }
});

it("selects assistant and global defaults and requires the original provider of an existing session", async () => {
  const f = await setup();
  const device = await f.enroll();
  const client = await f.client(device);
  await client.hello();
  const global = {
    type: "models.setDefault", id: "global", provider: "deepseek", model: "deepseek-v4-pro",
  } as const;
  expect(await command(client, global)).toMatchObject({ status: "accepted" });
  expect(await command(client, { ...global, id: "other", assistantId: "other", model: "deepseek-flash" }))
    .toMatchObject({ status: "accepted" });
  expect(await command(client, { ...global, id: "unknown-model", model: "unknown" })).toMatchObject({ reason: "model_not_found" });
  expect(await command(client, { ...global, id: "unknown-assistant", assistantId: "missing" }))
    .toMatchObject({ reason: "assistant_not_found" });
  expect((await list(client)).defaults).toEqual([
    { provider: "deepseek", model: "deepseek-v4-pro" },
    { assistantId: "other", provider: "deepseek", model: "deepseek-flash" },
  ]);
  const first = await command(client, { type: "send", id: "global-send", text: "hello" });
  const second = await command(client, { type: "send", id: "assistant-send", assistantId: "other", text: "hello" });
  expect((await f.provider.chat(0)).request.model).toBe("deepseek-v4-pro");
  expect((await f.provider.chat(1)).request.model).toBe("deepseek-flash");
  await f.restart();

  const returning = await f.client(device);
  await returning.hello();
  returning.send({ type: "sessions.list" });
  expect((await returning.frame("sessions.list")).sessions).toEqual(expect.arrayContaining([
    expect.objectContaining({ id: first.sessionId, provider: "deepseek" }),
    expect.objectContaining({ id: second.sessionId, provider: "deepseek" }),
  ]));
  expect(await command(returning, {
    type: "send", id: "wrong-provider", sessionId: first.sessionId, provider: "codex", text: "hello",
  })).toMatchObject({ reason: "provider_mismatch" });
  expect(await command(returning, { type: "send", id: "again", sessionId: first.sessionId, text: "hello" }))
    .toMatchObject({ status: "accepted" });
  expect((await f.provider.chat(2)).request.model).toBe("deepseek-v4-pro");
});

it("rejects all model writes on standby before verifying or launching Codex", async () => {
  const transport = vi.fn<typeof fetch>();
  const f = await setup({ deepSeekTransport: transport });
  const device = await f.enroll();
  using db = new DatabaseSync(f.filename);
  db.exec("UPDATE nodes SET role = 'standby'");
  await f.restart();
  const client = await f.client(device);
  await client.hello();
  const writes: Command[] = [
    { type: "models.setKey", id: "set", provider: "deepseek", apiKey: testKey() },
    { type: "models.removeKey", id: "remove", provider: "deepseek" },
    { type: "models.setDefault", id: "default", provider: "deepseek", model: "deepseek-flash" },
    { type: "models.codex.login.start", id: "start" },
    { type: "models.codex.login.cancel", id: "cancel" },
    { type: "models.codex.logout", id: "logout" },
  ];
  for (const value of writes) {
    expect(await command(client, value)).toMatchObject({ reason: "not_primary" });
  }
  expect((await list(client)).providers[1]).toMatchObject({ provider: "codex", login: "unavailable" });
  expect(transport).not.toHaveBeenCalled();
  expect(f.store.eventsAfter(0, 10)).toEqual([]);
  expect(client.frames.some(({ type }) => type === "models.codex.login")).toBe(false);
});
