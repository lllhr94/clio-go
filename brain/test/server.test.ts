import { once } from "node:events";
import { DatabaseSync } from "node:sqlite";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { BrainEvent, Command } from "@clio/protocol";
import { RESTART_REASON } from "../src/brain.ts";
import { Fixture, rejectedUpgrade, testUsage } from "./fixtures.ts";

let fixture: Fixture | undefined;
async function setup(primary = true): Promise<Fixture> {
  fixture = new Fixture();
  if (primary) fixture.store.transaction(() => fixture!.store.promote());
  await fixture.start();
  return fixture;
}

afterEach(async () => {
  await fixture?.close();
  fixture = undefined;
});

describe("device authorization", () => {
  it("consumes a code atomically once and stores fixed-size hashes", async () => {
    const f = await setup();
    const code = f.auth.issueCode()!;
    expect(Buffer.from(code, "base64url")).toHaveLength(16);
    const [left, right] = await Promise.all([f.pair(code), f.pair(code)]);
    expect([left.status, right.status].sort()).toEqual([200, 401]);
    const paired = await (left.ok ? left : right).json() as { deviceToken: string; deviceId: string };
    expect(Buffer.from(paired.deviceToken.split(".")[1]!, "base64url")).toHaveLength(32);
    using db = new DatabaseSync(f.filename);
    const storedCode = db.prepare("SELECT code_hash, used_at FROM pairing_codes").get()!;
    const storedDevice = db.prepare("SELECT token_hash FROM devices").get()!;
    expect(storedCode.code_hash).toHaveLength(32);
    expect(storedDevice.token_hash).toHaveLength(32);
    expect(storedCode.used_at).toBe(f.clock.now);
    expect(JSON.stringify(f.store.devices())).not.toContain(paired.deviceToken);
  });

  it("keeps an invitation usable if device creation rolls back", async () => {
    const f = await setup();
    const code = f.auth.issueCode()!;
    using db = new DatabaseSync(f.filename);
    db.exec("CREATE TRIGGER fail_device BEFORE INSERT ON devices BEGIN SELECT RAISE(ABORT, 'test'); END");
    expect((await f.pair(code)).status).toBe(503);
    db.exec("DROP TRIGGER fail_device");
    expect((await f.pair(code)).status).toBe(200);
    expect((await f.pair(code)).status).toBe(401);
  });

  it("expires at ten minutes and rate limits failures by socket address", async () => {
    const f = await setup();
    const code = f.auth.issueCode()!;
    f.clock.now += 10 * 60_000;
    expect((await f.pair(code)).status).toBe(401);
    for (let index = 1; index < 5; index++) {
      const forgedHeaders = { "x-forwarded-for": `client-${index}` };
      expect((await f.pair("invalid", undefined, forgedHeaders)).status).toBe(400);
    }
    const fresh = f.auth.issueCode()!;
    expect((await f.pair(fresh)).status).toBe(429);
    f.clock.now += 10 * 60_000;
    expect((await f.pair(f.auth.issueCode()!)).status).toBe(200);
  });

  it("rejects missing and wrong tokens and rejects browser origins", async () => {
    const f = await setup();
    const { deviceToken } = await f.enroll();
    const ws = f.url.replace("http", "ws") + "/ws";
    const changed = deviceToken.slice(0, -1) + (deviceToken.endsWith("A") ? "B" : "A");
    expect(await rejectedUpgrade(ws)).toBe(401);
    expect(await rejectedUpgrade(ws, `Bearer ${changed}`)).toBe(401);
    expect(await rejectedUpgrade(ws, `Bearer ${deviceToken}`, "https://example.invalid")).toBe(403);
  });

  it("detaches every socket of a revoked device and leaves other devices connected", async () => {
    const f = await setup();
    const first = await f.enroll("first");
    const second = await f.enroll("second");
    const a = await f.client(first);
    const b = await f.client(first);
    const unaffected = await f.client(second);
    await Promise.all([a.hello(), b.hello(), unaffected.hello()]);
    const closed = [once(a.socket, "close"), once(b.socket, "close")];
    expect(f.service?.revokeDevice(first.deviceId)).toBe("revoked");
    await Promise.all(closed);
    const ws = f.url.replace("http", "ws") + "/ws";
    expect(await rejectedUpgrade(ws, `Bearer ${first.deviceToken}`)).toBe(401);
    unaffected.send({ type: "sessions.list" });
    expect((await unaffected.frame("sessions.list")).sessions).toEqual([]);
  });
});

describe("commands and recovery", () => {
  it("rejects all standby writes and keeps the original rejected receipt after promotion", async () => {
    const f = await setup();
    const device = await f.enroll();
    const invite = f.auth.issueCode()!;
    const primary = f.store.node();
    using db = new DatabaseSync(f.filename);
    db.exec("UPDATE nodes SET role = 'standby'");
    await f.restart();
    expect(f.auth.issueCode()).toBeUndefined();
    expect((await f.pair(invite)).status).toBe(409);
    const client = await f.client(device);
    await client.hello();
    expect(await client.frame("welcome")).toMatchObject({ role: "standby", epoch: primary.epoch });
    const writes: Command[] = [
      { type: "send", id: "sent", text: "你好" },
      { type: "stop", id: "stop", sessionId: "session" },
      { type: "memory.confirm", id: "confirm", memoryId: "memory" },
      { type: "memory.update", id: "update", memoryId: "memory", text: "记忆" },
      { type: "memory.delete", id: "delete", memoryId: "memory" },
    ];
    for (const command of writes) {
      client.send(command);
      expect(await client.frame("receipt", (value) => value.id === command.id)).toMatchObject({
        status: "rejected", reason: "not_primary",
      });
    }
    expect(f.store.latestSeq()).toBe(0);
    expect(f.provider.chats).toHaveLength(0);
    const closed = once(client.socket, "close");
    expect(f.service?.promote()).toEqual({ ...primary, epoch: primary.epoch + 1 });
    expect((await closed)[0]).toBe(4001);
    const newClient = await f.client(device);
    await newClient.hello();
    newClient.send(writes[0]!);
    expect(await newClient.frame("receipt")).toMatchObject({ status: "rejected", reason: "not_primary" });
  });

  it("commits monotonic event sequences, deduplicates sends and rejects conflicting reuse", async () => {
    const f = await setup();
    const client = await f.client(await f.enroll());
    await client.hello();
    const command = { type: "send", id: "first", text: "这一条只执行一次" } as const;
    client.send(command);
    const accepted = await client.frame("receipt", (value) => value.status === "accepted");
    client.send(command);
    const duplicate = await client.frame("receipt", (value) => value.status === "duplicate");
    expect(duplicate).toEqual({ ...accepted, status: "duplicate" });
    client.send({ ...command, text: "正文不同" });
    expect(await client.frame("receipt", (value) => value.status === "rejected")).toMatchObject({ reason: "id_conflict" });
    const call = await f.provider.chat();
    const before = f.store.latestSeq();
    call.text("一次🐈");
    await client.frame("delta");
    expect(f.store.latestSeq()).toBe(before);
    expect(f.store.messages(accepted.sessionId!, undefined, 1)[0]).toMatchObject({ status: "generating", text: "" });
    call.finish();
    await client.frame("event", (event) => event.kind === "message.completed");
    const events = f.store.eventsAfter(0, 100);
    expect(events.map(({ seq }) => seq)).toEqual([1, 2, 3, 4]);
    expect(events[3]).toMatchObject({ kind: "message.completed", text: "一次🐈" });
    expect(f.provider.chats).toHaveLength(1);

    client.send({ type: "messages.list", sessionId: accepted.sessionId!, limit: 1 });
    const last = await client.frame("messages.list");
    expect(last.messages[0]).toMatchObject({ seq: 3, status: "completed", text: "一次🐈" });
    client.send({ type: "messages.list", sessionId: accepted.sessionId!, limit: 1, beforeSeq: last.nextBeforeSeq });
    const earlier = await client.frame("messages.list", (frame) => !frame.nextBeforeSeq);
    expect(earlier.messages[0]).toMatchObject({ seq: 2, role: "user" });

    using db = new DatabaseSync(f.filename);
    expect(db.prepare("SELECT input_tokens, cache_read_tokens, total_tokens FROM model_usage WHERE purpose = 'chat'").get())
      .toEqual({ input_tokens: testUsage.input, cache_read_tokens: testUsage.cacheRead, total_tokens: testUsage.total });
  });

  it("rolls back projections and sequences when writing the receipt fails", async () => {
    const f = await setup();
    const client = await f.client(await f.enroll());
    await client.hello();
    const input = { type: "send", id: "retry", text: "事务要完整" } as const;
    using db = new DatabaseSync(f.filename);
    db.exec("CREATE TRIGGER fail_receipt BEFORE INSERT ON receipts BEGIN SELECT RAISE(ABORT, 'test'); END");
    client.send(input);
    expect(await client.frame("error")).toMatchObject({ code: "temporary_failure" });
    expect(f.store.latestSeq()).toBe(0);
    expect(f.store.sessions()).toEqual([]);
    expect(f.provider.chats).toHaveLength(0);
    db.exec("DROP TRIGGER fail_receipt");
    client.send(input);
    expect(await client.frame("receipt")).toMatchObject({ status: "accepted", seq: 3 });
    expect(f.store.eventsAfter(0, 10).map(({ seq }) => seq)).toEqual([1, 2, 3]);
  });

  it("replays the event tail before a live snapshot and continues at UTF-16 offsets", async () => {
    const f = await setup();
    const device = await f.enroll();
    const first = await f.client(device);
    await first.hello();
    first.send({ type: "send", id: "stream", text: "测试断线" });
    const receipt = await first.frame("receipt");
    const chat = await f.provider.chat();
    const created = await first.frame("event", (event) => event.kind === "session.created");
    chat.text("🐈");
    await first.frame("delta");
    await first.close();

    chat.text("离线");
    const second = await f.client(device);
    await second.hello(created.seq);
    expect(second.frames.map((frame) => frame.type)).toEqual(["welcome", "event", "event", "snapshot", "ready"]);
    expect(second.frames.filter((frame) => frame.type === "event").map((event) => event.seq)).toEqual([2, 3]);
    expect(await second.frame("snapshot")).toEqual({ type: "snapshot", messageId: receipt.messageId, text: "🐈离线" });
    chat.text("回来");
    expect(await second.frame("delta")).toEqual({ type: "delta", messageId: receipt.messageId, offset: 4, text: "回来" });
    await second.close();
    chat.finish();

    const third = await f.client(device);
    await third.hello(receipt.seq);
    expect(third.frames.map((frame) => frame.type)).toEqual(["welcome", "event", "ready"]);
    expect(third.frames[1]).toMatchObject({ seq: 4, kind: "message.completed", text: "🐈离线回来" });
  });

  it("lets separate sessions run and stops exactly one active turn durably", async () => {
    const f = await setup();
    const client = await f.client(await f.enroll());
    await client.hello();
    client.send({ type: "send", id: "send-a", text: "第一个会话" });
    const accepted = await client.frame("receipt", (r) => r.id === "send-a");
    const first = await f.provider.chat();
    first.text("已有一段");
    await client.frame("delta");
    client.send({ type: "send", id: "busy", sessionId: accepted.sessionId, text: "同一会话" });
    expect(await client.frame("receipt", (r) => r.id === "busy")).toMatchObject({ reason: "session_busy" });
    client.send({ type: "send", id: "send-b", text: "另起一段" });
    const second = await f.provider.chat(1);
    const stop = { type: "stop", id: "stop", sessionId: accepted.sessionId! } as const;
    client.send(stop);
    const stopped = await client.frame("event", (event) => event.kind === "turn.stopped");
    expect(stopped).toMatchObject({ messageId: accepted.messageId, text: "已有一段" });
    expect(first.request.signal.aborted).toBe(true);
    expect(second.request.signal.aborted).toBe(false);
    client.send(stop);
    expect(await client.frame("receipt", (receipt) => receipt.status === "duplicate")).toMatchObject({ seq: stopped.seq });
    expect(f.store.messages(accepted.sessionId!, undefined, 1)[0]).toMatchObject({ status: "stopped", text: "已有一段" });
  });

  it("includes a terminal event committed while earlier events are being replayed", async () => {
    const f = await setup();
    const device = await f.enroll();
    const first = await f.client(device);
    await first.hello();
    first.send({ type: "send", id: "replay-race", text: "同时补发和完成" });
    const chat = await f.provider.chat();
    chat.text("这时结束");

    const read = f.store.eventsAfter.bind(f.store);
    vi.spyOn(f.store, "eventsAfter").mockImplementationOnce((seq, limit) => {
      const page = read(seq, limit);
      chat.finish();
      return page;
    });
    const returning = await f.client(device);
    await returning.hello();
    expect(returning.frames.filter((frame) => frame.type === "event").map(({ seq }) => seq)).toEqual([1, 2, 3, 4]);
    expect(returning.frames.some(({ type }) => type === "snapshot")).toBe(false);
    expect(returning.frames.at(-1)).toEqual({ type: "ready", seq: 4 });
  });

  it("recovers unfinished messages without re-running and preserves devices, codes and memories", async () => {
    const f = await setup();
    const device = await f.enroll();
    const secondCode = f.auth.issueCode()!;
    const previous = f.store.node();
    const client = await f.client(device);
    await client.hello();
    const command = { type: "send", id: "crash", text: "记住：我周三学琴" } as const;
    client.send(command);
    const receipt = await client.frame("receipt");
    const chat = await f.provider.chat();
    chat.text("留在内存");
    await client.frame("delta");
    await f.restart();
    expect(f.store.node()).toEqual(previous);
    const after = await f.client(device);
    await after.hello(receipt.seq);
    const failed = await after.frame("event", (event) => event.kind === "message.failed");
    expect(failed).toMatchObject({ messageId: receipt.messageId, text: "", reason: RESTART_REASON, seq: receipt.seq! + 1 });
    after.send(command);
    expect(await after.frame("receipt")).toEqual({ ...receipt, status: "duplicate" });
    expect(f.provider.chats).toHaveLength(1);
    expect(f.store.memories()).toMatchObject([{ status: "confirmed", text: "我周三学琴" }]);
    expect((await f.pair(secondCode)).status).toBe(200);
    await f.restart();
    expect(f.store.eventsAfter(receipt.seq!, 10)).toHaveLength(1);
  });

  it("saves finished partial replies with fixed failure text and never leaks upstream errors", async () => {
    const f = await setup();
    const client = await f.client(await f.enroll());
    await client.hello();
    client.send({ type: "send", id: "error", text: "有错误" });
    const chat = await f.provider.chat();
    chat.text("已有正文");
    chat.fail(new Error("upstream contained Bearer demo-sensitive-text"));
    const failed = await client.frame("event", (event) => event.kind === "message.failed");
    expect(failed).toMatchObject({ text: "已有正文", reason: "DeepSeek 暂时无法完成回复" });
    expect(JSON.stringify(f.store.eventsAfter(0, 20))).not.toContain("demo-sensitive-text");
  });
});

describe("assistant memory", () => {
  it("keeps prompts stable across turns and includes only confirmed memories for this assistant", async () => {
    const f = await setup();
    const client = await f.client(await f.enroll());
    await client.hello();
    f.provider.facts = ["我不喝咖啡", "猜出来的事实"];
    client.send({ type: "send", id: "first", text: "我不喝咖啡，早上喝水。" });
    const { sessionId } = await client.frame("receipt");
    const first = await f.provider.chat();
    first.text("那家店也卖茶。");
    first.finish();
    const proposed = await client.frame("event", (event) => event.kind === "memory.proposed") as
      Extract<BrainEvent, { kind: "memory.proposed" }>;

    f.clock.now += 2 * 3_600_000;
    f.provider.facts = [];
    client.send({ type: "send", id: "second", sessionId, text: "今天吃什么？" });
    const second = await f.provider.chat(1);
    expect(second.request.systemPrompt).toBe(first.request.systemPrompt);
    expect(second.request.systemPrompt).not.toContain("咖啡");
    expect(second.request.messages[0]).toEqual(first.request.messages[0]);
    expect(second.request.messages.at(-1)?.content).toContain("距上次聊天已过 2 小时");
    expect(second.request.systemPrompt).not.toContain("2026");
    second.text("煮碗面？");
    second.finish();
    await client.frame("event", (event) => event.kind === "message.completed" && event.text === "煮碗面？");

    client.send({ type: "memory.confirm", id: "confirm", memoryId: proposed.memoryId });
    const confirmed = await client.frame("receipt", (receipt) => receipt.id === "confirm");
    expect(confirmed.status).toBe("accepted");
    client.send({ type: "send", id: "third", sessionId, text: "明早呢？" });
    const third = await f.provider.chat(2);
    expect(third.request.systemPrompt).toContain("我不喝咖啡");

    client.send({ type: "send", id: "different", assistantId: "other", text: "早上好" });
    const other = await f.provider.chat(3);
    expect(other.request.systemPrompt).not.toContain("我不喝咖啡");
    expect(f.store.memories()).toHaveLength(1);
    expect(f.provider.extractions[0]?.messages).toEqual([
      { role: "user", content: "我不喝咖啡，早上喝水。", timestamp: first.request.messages[0]?.timestamp },
    ]);
  });

  it("lists, updates and deletes memory idempotently without retaining memory text in events", async () => {
    const f = await setup();
    const client = await f.client(await f.enroll());
    await client.hello();
    client.send({ type: "send", id: "remember", text: "请记住：我最近在学做面包" });
    const chat = await f.provider.chat();
    expect(chat.request.systemPrompt).toContain("我最近在学做面包");
    client.send({ type: "memory.list" });
    const list = await client.frame("memory.list");
    const memory = list.memories[0]!;
    expect(memory).toMatchObject({ text: "我最近在学做面包", status: "confirmed", assistantId: "default" });
    client.send({ type: "memory.update", id: "edit", memoryId: memory.id, text: "我最近在做碱水面包" });
    expect(await client.frame("receipt", (r) => r.id === "edit")).toMatchObject({ status: "accepted" });
    expect(f.store.memory(memory.id)).toMatchObject({ text: "我最近在做碱水面包", status: "confirmed" });
    const remove = { type: "memory.delete", id: "delete", memoryId: memory.id } as const;
    client.send(remove);
    expect(await client.frame("receipt", (r) => r.id === "delete")).toMatchObject({ status: "accepted" });
    client.send(remove);
    expect(await client.frame("receipt", (r) => r.status === "duplicate")).toMatchObject({ id: "delete" });
    expect(f.store.memories()).toEqual([]);
    const events = f.store.eventsAfter(0, 20).filter((event) => event.kind.startsWith("memory."));
    expect(JSON.stringify(events)).not.toContain("面包");
  });
});
