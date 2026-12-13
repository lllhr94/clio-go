import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { expect } from "vitest";
import { WebSocket } from "ws";
import { serverMessageSchema } from "@clio/protocol";
import type { ClientMessage, PairResponse, ServerMessage } from "@clio/protocol";
import { DeviceAuth } from "../src/auth.ts";
import type { ModelProvider, ModelRequest, ModelResult } from "../src/engine/provider.ts";
import type { KeyVerification } from "../src/engine/deepseek.ts";
import { ModelSettings } from "../src/models.ts";
import type { CodexOAuth } from "../src/engine/codex.ts";
import { createBrainServer } from "../src/server.ts";
import { BrainStore } from "../src/storage/store.ts";

export const testUsage = { input: 12, output: 4, cacheRead: 6, cacheWrite: 0, total: 22 };

interface Chat {
  request: ModelRequest;
  text: (text: string) => void;
  finish: (result?: ModelResult) => void;
  fail: (error: Error) => void;
}

export class FakeProvider implements ModelProvider {
  readonly models = ["deepseek-flash", "deepseek-v4-pro"];
  readonly chats: Chat[] = [];
  readonly extractions: ModelRequest[] = [];
  facts: string[] = [];

  verifyKey(): Promise<KeyVerification> {
    return Promise.resolve("valid");
  }

  stream(request: ModelRequest, onText: (text: string) => void): Promise<ModelResult> {
    if (request.purpose === "memory") {
      this.extractions.push(request);
      onText(JSON.stringify({ facts: this.facts }));
      return Promise.resolve({ status: "completed", usage: testUsage });
    }
    const { promise, resolve, reject } = Promise.withResolvers<ModelResult>();
    const finish = (result: ModelResult = { status: "completed", usage: testUsage }) => resolve(result);
    this.chats.push({ request, text: onText, finish, fail: reject });
    request.signal.addEventListener("abort", () => finish({ status: "failed", reason: "unavailable" }), { once: true });
    return promise;
  }

  async chat(index = 0): Promise<Chat> {
    await expect.poll(() => this.chats[index]).toBeDefined();
    return this.chats[index]!;
  }
}

export class Client {
  readonly socket: WebSocket;
  readonly frames: ServerMessage[] = [];
  readonly rawFrames: string[] = [];

  private constructor(socket: WebSocket) {
    this.socket = socket;
    socket.on("message", (value) => {
      const frame = value.toString();
      this.rawFrames.push(frame);
      this.frames.push(serverMessageSchema.parse(JSON.parse(frame)));
    });
  }

  static async connect(url: string, token: string): Promise<Client> {
    const client = new Client(new WebSocket(url, { headers: { Authorization: `Bearer ${token}` } }));
    await once(client.socket, "open");
    return client;
  }

  send(message: ClientMessage): void {
    this.socket.send(JSON.stringify(message));
  }

  async hello(lastSeq?: number): Promise<void> {
    this.send({ type: "hello", lastSeq });
    await this.frame("ready");
  }

  async frame<T extends ServerMessage["type"]>(
    type: T,
    predicate: (value: Extract<ServerMessage, { type: T }>) => boolean = () => true,
    after = 0,
  ): Promise<Extract<ServerMessage, { type: T }>> {
    const find = () => this.frames.slice(after).find(
      (frame): frame is Extract<ServerMessage, { type: T }> => frame.type === type
        && predicate(frame as Extract<ServerMessage, { type: T }>),
    );
    await expect.poll(find).toBeDefined();
    return find()!;
  }

  async close(): Promise<void> {
    const closed = once(this.socket, "close");
    this.socket.close();
    await closed;
  }
}

interface FixtureOptions {
  legacyKey?: string;
  codexOAuth?: CodexOAuth;
  codexTransport?: typeof fetch;
  deepSeekTransport?: typeof fetch;
}

export class Fixture {
  readonly directory = mkdtempSync(join(tmpdir(), "clio-brain-"));
  readonly filename = join(this.directory, "brain.sqlite");
  readonly provider = new FakeProvider();
  readonly clock = { now: Date.parse("2026-12-13T11:00:00Z") };
  readonly fatal: string[] = [];
  store = new BrainStore(this.filename);
  service: ReturnType<typeof createBrainServer> | undefined;
  url = "";
  readonly #options: FixtureOptions;

  constructor(options: FixtureOptions = {}) {
    this.#options = options;
  }

  get auth(): DeviceAuth {
    return new DeviceAuth(this.store, () => this.clock.now);
  }

  async start(): Promise<void> {
    const { legacyKey, deepSeekTransport, codexOAuth, codexTransport } = this.#options;
    const models = new ModelSettings({
      store: this.store,
      keyFile: join(this.directory, "model-keyring.key"),
      legacyKey, deepSeekTransport,
      codexLoginFile: join(this.directory, "chatgpt-login.enc"),
      codexOAuth: codexOAuth ?? {
        name: "ChatGPT (test)",
        toAuth: async (current) => ({ apiKey: current.access }),
        login: () => Promise.reject(new Error("no ChatGPT in tests")),
        refresh: () => Promise.reject(new Error("no ChatGPT in tests")),
      },
      codexTransport: codexTransport ?? (() => Promise.reject(new Error("no ChatGPT in tests"))),
      deepSeek: deepSeekTransport ? undefined : this.provider,
    });
    this.service = createBrainServer({
      store: this.store,
      models,
      assistants: new Map([
        ["default", { identity: "默认助手", persona: "说具体的事。" }],
        ["other", { identity: "另一个助手", persona: "直接给结论。" }],
      ]),
      timeZone: "Asia/Shanghai",
      now: () => this.clock.now,
      fatal: () => this.fatal.push("unexpected fatal error"),
    });
    const http = this.service.http;
    http.listen(0, "127.0.0.1");
    await once(http, "listening");
    this.url = `http://127.0.0.1:${(http.address() as AddressInfo).port}`;
  }

  async restart(): Promise<void> {
    await this.service?.close();
    this.service = undefined;
    this.store.close();
    this.store = new BrainStore(this.filename);
    await this.start();
  }

  pair(code: string, name = "Test device", additionalHeaders?: Record<string, string>): Promise<Response> {
    return fetch(`${this.url}/pair`, {
      method: "POST",
      headers: { "content-type": "application/json", ...additionalHeaders },
      body: JSON.stringify({ code, deviceName: name }),
    });
  }

  async enroll(name?: string): Promise<PairResponse> {
    const code = this.auth.issueCode()!;
    const response = await this.pair(code, name);
    expect(response.status).toBe(200);
    return await response.json() as PairResponse;
  }

  async client(enrolled: PairResponse): Promise<Client> {
    return Client.connect(this.url.replace("http", "ws") + "/ws", enrolled.deviceToken);
  }

  async close(): Promise<void> {
    await this.service?.close();
    this.store.close();
    rmSync(this.directory, { recursive: true, force: true });
    expect(this.fatal).toEqual([]);
  }
}

export async function rejectedUpgrade(url: string, authorization?: string, origin?: string): Promise<number> {
  const socket = new WebSocket(url, {
    headers: {
      ...(authorization && { authorization }),
      ...(origin && { origin }),
    },
  });
  return new Promise((resolve, reject) => {
    socket.on("error", reject);
    socket.once("unexpected-response", (_request, response) => {
      response.resume();
      socket.terminate();
      resolve(response.statusCode ?? 0);
    });
    socket.once("open", () => {
      socket.terminate();
      reject(new Error("An unauthorized socket opened."));
    });
  });
}
