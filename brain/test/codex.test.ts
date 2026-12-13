import { readdirSync, readFileSync } from "node:fs";
import { zstdDecompressSync } from "node:zlib";
import { afterEach, expect, it } from "vitest";
import { rateLimitsFromHeaders } from "../src/engine/codex.ts";
import type { CodexOAuth } from "../src/engine/codex.ts";
import { Fixture } from "./fixtures.ts";
import type { Client } from "./fixtures.ts";

type OAuthCredential = Awaited<ReturnType<CodexOAuth["login"]>>;
type ProviderAuthInteraction = Parameters<CodexOAuth["login"]>[0];

const synthetic = "synthetic-refresh-token-for-tests";
let fixture: Fixture | undefined;

function base64url(value: unknown): string {
  return Buffer.from(JSON.stringify(value)).toString("base64url");
}

function accessToken(): string {
  const claims = { "https://api.openai.com/auth": { chatgpt_account_id: "account-for-tests" } };
  return `${base64url({ alg: "none" })}.${base64url(claims)}.signature`;
}

function credential(expires = Date.now() + 3_600_000): OAuthCredential {
  return { type: "oauth", access: accessToken(), refresh: synthetic, expires, accountId: "account-for-tests" };
}

/** A device-code login that shows its code and then waits until `approve()` or the signal. */
function fakeOAuth(expires?: number) {
  let approve: (() => void) | undefined;
  let fail: (() => void) | undefined;
  const refreshed: string[] = [];
  const oauth: CodexOAuth = {
    name: "ChatGPT (test)",
    toAuth: async (current) => ({ apiKey: current.access }),
    async login(interaction: ProviderAuthInteraction) {
      expect(await interaction.prompt({
        type: "select", message: "method",
        options: [{ id: "browser", label: "Browser" }, { id: "device_code", label: "Device code" }],
      })).toBe("device_code");
      interaction.notify({ type: "device_code", userCode: "ABCD-1234", verificationUri: "https://auth.openai.com/codex/device" });
      await new Promise<void>((resolve, reject) => {
        approve = resolve;
        fail = () => reject(new Error("private error details"));
        interaction.signal.addEventListener("abort", () => reject(new Error("aborted")), { once: true });
      });
      return credential(expires);
    },
    async refresh(old) {
      refreshed.push(old.refresh);
      return credential();
    },
  };
  return { oauth, approve: () => approve?.(), fail: () => fail?.(), refreshed };
}

function sse(events: unknown[], headers: Record<string, string> = {}): Response {
  const body = events.map((event) => `data: ${JSON.stringify(event)}\n\n`).join("");
  return new Response(body, { status: 200, headers: { "content-type": "text/event-stream", ...headers } });
}

const reply = [
  { type: "response.created", response: { id: "resp_1" } },
  { type: "response.output_item.added", output_index: 0, item: { type: "message", id: "msg_1", role: "assistant", content: [] } },
  { type: "response.output_text.delta", output_index: 0, delta: "你" },
  { type: "response.output_text.delta", output_index: 0, delta: "好" },
  {
    type: "response.output_item.done", output_index: 0,
    item: { type: "message", id: "msg_1", role: "assistant", status: "completed", content: [{ type: "output_text", text: "你好" }] },
  },
  {
    type: "response.completed",
    response: {
      id: "resp_1", status: "completed",
      usage: { input_tokens: 12, output_tokens: 4, total_tokens: 16, input_tokens_details: { cached_tokens: 6 } },
    },
  },
];

async function list(client: Client) {
  const after = client.frames.length;
  client.send({ type: "models.list" });
  return client.frame("models.list", undefined, after);
}

afterEach(async () => {
  await fixture?.close();
  fixture = undefined;
});

it("logs in with a device code shown only to the initiating device and keeps the login out of the database", async () => {
  const login = fakeOAuth();
  const f = fixture = new Fixture({ codexOAuth: login.oauth });
  f.store.promote();
  await f.start();
  const device = await f.enroll();
  const client = await f.client(device);
  const other = await f.client(await f.enroll());
  await Promise.all([client.hello(), other.hello()]);

  expect((await list(client)).providers[1]).toMatchObject({ provider: "codex", login: "signed_out", chatAvailable: true });

  const start = { type: "models.codex.login.start", id: "phone-login" } as const;
  client.send(start);
  expect(await client.frame("receipt", ({ id }) => id === start.id)).toMatchObject({ status: "accepted" });
  const challenge = await client.frame("models.codex.login");
  expect(challenge).toEqual({
    type: "models.codex.login", status: "pending", loginId: start.id,
    verificationUrl: "https://auth.openai.com/codex/device", userCode: "ABCD-1234",
  });

  await client.close();
  const returning = await f.client(device);
  await returning.hello();
  expect(await returning.frame("models.codex.login")).toEqual(challenge);
  other.send({ type: "models.codex.login.start", id: "another-login" });
  expect(await other.frame("receipt", ({ id }) => id === "another-login")).toMatchObject({ reason: "codex_login_in_progress" });

  login.approve();
  expect(await returning.frame("models.codex.login", ({ status }) => status === "succeeded"))
    .toEqual({ type: "models.codex.login", loginId: start.id, status: "succeeded" });
  expect((await list(other)).providers[1]).toMatchObject({ login: "signed_in" });
  expect(other.frames.some(({ type }) => type === "models.codex.login")).toBe(false);
  expect(other.rawFrames.join("\n")).not.toContain("ABCD-1234");

  // The login sits encrypted in its own file, never in the database or its WAL.
  const files = readdirSync(f.directory);
  expect(files).toContain("chatgpt-login.enc");
  for (const name of files.filter((file) => file.startsWith("brain.sqlite"))) {
    expect(readFileSync(`${f.directory}/${name}`).includes(synthetic)).toBe(false);
  }
  expect(readFileSync(`${f.directory}/chatgpt-login.enc`).includes(synthetic)).toBe(false);
  expect(returning.rawFrames.join("\n")).not.toContain(synthetic);

  returning.send({ type: "models.codex.logout", id: "logout" });
  expect(await returning.frame("receipt", ({ id }) => id === "logout")).toMatchObject({ status: "accepted" });
  expect((await list(returning)).providers[1]).toMatchObject({ login: "signed_out" });
  expect(readdirSync(f.directory)).not.toContain("chatgpt-login.enc");
});

it("lets only the initiating device cancel, and reports failures without upstream details", async () => {
  const login = fakeOAuth();
  const f = fixture = new Fixture({ codexOAuth: login.oauth });
  f.store.promote();
  await f.start();
  const client = await f.client(await f.enroll());
  const other = await f.client(await f.enroll());
  await Promise.all([client.hello(), other.hello()]);

  client.send({ type: "models.codex.login.start", id: "start" });
  await client.frame("models.codex.login");
  other.send({ type: "models.codex.login.cancel", id: "other-cancel" });
  expect(await other.frame("receipt", ({ id }) => id === "other-cancel")).toMatchObject({ reason: "codex_login_not_found" });
  client.send({ type: "models.codex.login.cancel", id: "cancel" });
  expect(await client.frame("receipt", ({ id }) => id === "cancel")).toMatchObject({ status: "accepted" });
  expect(await client.frame("models.codex.login", ({ status }) => status === "cancelled"))
    .toEqual({ type: "models.codex.login", loginId: "start", status: "cancelled" });

  client.send({ type: "models.codex.login.start", id: "again" });
  await client.frame("models.codex.login", ({ loginId, status }) => loginId === "again" && status === "pending");
  login.fail();
  expect(await client.frame("models.codex.login", ({ loginId, status }) => loginId === "again" && status !== "pending"))
    .toEqual({ type: "models.codex.login", loginId: "again", status: "failed", reason: "codex_login_failed" });
  expect(client.rawFrames.join("\n")).not.toContain("private error details");
});

it("chats through ChatGPT with no tools in the request and records the quota headers", async () => {
  const login = fakeOAuth();
  const bodies: Record<string, unknown>[] = [];
  const urls: string[] = [];
  const f = fixture = new Fixture({
    codexOAuth: login.oauth,
    codexTransport: async (input, init) => {
      urls.push(String(input instanceof Request ? input.url : input));
      const raw = Buffer.from(init?.body as Uint8Array | string);
      const zstd = new Headers(init?.headers).get("content-encoding") === "zstd";
      bodies.push(JSON.parse((zstd ? zstdDecompressSync(raw) : raw).toString("utf8")) as Record<string, unknown>);
      return sse(reply, {
        "x-codex-primary-used-percent": "24", "x-codex-primary-window-minutes": "300", "x-codex-primary-reset-at": "1700000000",
        "x-codex-secondary-used-percent": "72", "x-codex-secondary-window-minutes": "10080",
      });
    },
  });
  f.store.promote();
  await f.start();
  const client = await f.client(await f.enroll());
  await client.hello();

  client.send({ type: "send", id: "signed-out", provider: "codex", text: "hello" });
  await client.frame("receipt", ({ id }) => id === "signed-out");
  expect(await client.frame("event", (frame) => frame.kind === "message.failed"))
    .toMatchObject({ reason: "请在 App 的模型设置中登录 ChatGPT" });
  expect(bodies).toEqual([]);

  client.send({ type: "models.codex.login.start", id: "login" });
  await client.frame("models.codex.login", ({ status }) => status === "pending");
  login.approve();
  await client.frame("models.codex.login", ({ status }) => status === "succeeded");

  client.send({ type: "send", id: "hello", provider: "codex", text: "你好呀" });
  expect(await client.frame("event", (frame) => frame.kind === "message.completed"))
    .toMatchObject({ text: "你好" });
  // The reply, then memory extraction on the same provider: neither carries tools.
  await expect.poll(() => bodies.length).toBe(2);
  expect(new Set(urls)).toEqual(new Set(["https://chatgpt.com/backend-api/codex/responses"]));
  for (const body of bodies) {
    expect(body).not.toHaveProperty("tools");
    expect(body).toMatchObject({ model: "gpt-6.2-sol", store: false });
  }
  expect((await list(client)).providers[1]).toMatchObject({
    login: "signed_in",
    rateLimits: { fiveHour: { usedPercent: 24, resetsAt: 1_700_000_000_000 }, weekly: { usedPercent: 72, resetsAt: null } },
  });
});

it("refreshes an expiring login before chatting and keeps the fresh one", async () => {
  // Expires inside the five-minute refresh margin.
  const login = fakeOAuth(Date.now() + 60_000);
  const f = fixture = new Fixture({ codexOAuth: login.oauth, codexTransport: async () => sse(reply) });
  f.store.promote();
  await f.start();
  const client = await f.client(await f.enroll());
  await client.hello();
  client.send({ type: "models.codex.login.start", id: "login" });
  await client.frame("models.codex.login", ({ status }) => status === "pending");
  login.approve();
  await client.frame("models.codex.login", ({ status }) => status === "succeeded");

  client.send({ type: "send", id: "first", provider: "codex", text: "早" });
  await client.frame("event", (frame) => frame.kind === "message.completed");
  expect(login.refreshed).toEqual([synthetic]);
  const session = (await client.frame("receipt", ({ id }) => id === "first")).sessionId;
  client.send({ type: "send", id: "second", provider: "codex", sessionId: session, text: "再来" });
  await client.frame("event", (frame) => frame.kind === "message.completed" && frame.sessionId === session, client.frames.length);
  expect(login.refreshed).toEqual([synthetic]);
});

it("parses only well-formed quota windows", () => {
  expect(rateLimitsFromHeaders({}, 0)).toBeUndefined();
  expect(rateLimitsFromHeaders({ "x-codex-primary-used-percent": "abc", "x-codex-primary-window-minutes": "300" }, 0)).toBeUndefined();
  expect(rateLimitsFromHeaders({
    "x-codex-primary-used-percent": "130", "x-codex-primary-window-minutes": "300", "x-codex-primary-reset-after-seconds": "60",
  }, 1_000)).toEqual({ fiveHour: { usedPercent: 100, resetsAt: 61_000 } });
});
