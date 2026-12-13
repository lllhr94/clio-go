import { Agent, ProxyAgent } from "undici";
import { createModels, createProvider } from "@earendil-works/pi-ai/models";
import { openAICodexResponsesApi } from "@earendil-works/pi-ai/api/openai-codex-responses.lazy";
import { openaiCodexProvider } from "@earendil-works/pi-ai/providers/openai-codex";
import type { Credential, CredentialStore, Message, OAuthAuth, OAuthCredential, ProviderAuthInteraction, Usage } from "@earendil-works/pi-ai";
import type { CodexLogin, CodexStatus, Receipt } from "@clio/protocol";
import { SecretFile } from "../storage/model-key.ts";
import type { ModelProvider, ModelRequest, ModelResult, TokenUsage } from "./provider.ts";

type LoginFailure = Extract<NonNullable<Receipt["reason"]>, `codex_${string}`>;
type Challenge = Extract<CodexLogin, { status: "pending" }>;
type EmitLogin = (event: CodexLogin, deviceId: string) => void;
type RateLimits = NonNullable<CodexStatus["rateLimits"]>;

export const DEFAULT_CODEX_MODEL = "gpt-6.2-sol";
const verificationUrl = "https://auth.openai.com/codex/device";
const responsesUrl = "https://chatgpt.com/backend-api/codex/responses";
const userCode = /^[A-Z0-9]{3,10}(?:-[A-Z0-9]{3,10})?$/;
const providerId = "openai-codex";

/** pi-ai's ChatGPT OAuth (device-code login, refresh); tests replace it. */
export type CodexOAuth = OAuthAuth;

/** pi-ai's Codex provider, optionally with a replacement OAuth for tests. */
function codexProvider(oauth?: CodexOAuth) {
  const stock = openaiCodexProvider();
  if (!oauth) return stock;
  return createProvider({
    id: providerId, name: "OpenAI Codex", baseUrl: "https://chatgpt.com/backend-api",
    auth: { oauth }, models: stock.getModels(), api: openAICodexResponsesApi(),
  });
}

interface Options {
  /** Encrypted ChatGPT login. Kept out of the database so it never leaves this node. */
  credentials: SecretFile;
  oauth?: CodexOAuth;
  transport?: typeof fetch;
  /** HTTP proxy for chatgpt.com, where it is not reachable directly. */
  proxy?: string;
}

interface ActiveLogin {
  deviceId: string;
  loginId: string;
  controller: AbortController;
  emit: EmitLogin;
  challenge?: Challenge;
}

function counts(usage: Usage): TokenUsage {
  return { input: usage.input, output: usage.output, cacheRead: usage.cacheRead, cacheWrite: usage.cacheWrite, total: usage.totalTokens };
}

function percent(value: string | undefined): number | undefined {
  if (value === undefined) return undefined;
  const number = Number(value);
  return Number.isFinite(number) ? Math.min(100, Math.max(0, Math.round(number))) : undefined;
}

/**
 * Reads the quota windows the ChatGPT backend reports in `x-codex-*` response
 * headers. Unknown or malformed windows are left out.
 */
export function rateLimitsFromHeaders(headers: Record<string, string>, now: number): RateLimits | undefined {
  const limits: RateLimits = {};
  for (const slot of ["primary", "secondary"]) {
    const usedPercent = percent(headers[`x-codex-${slot}-used-percent`]);
    const minutes = Number(headers[`x-codex-${slot}-window-minutes`]);
    if (usedPercent === undefined || !Number.isFinite(minutes)) continue;
    const resetAt = Number(headers[`x-codex-${slot}-reset-at`]);
    const resetAfter = Number(headers[`x-codex-${slot}-reset-after-seconds`]);
    const resetsAt = Number.isFinite(resetAt) && resetAt > 0 ? resetAt * 1_000
      : Number.isFinite(resetAfter) && resetAfter >= 0 ? now + resetAfter * 1_000 : null;
    const window = { usedPercent, resetsAt };
    if (minutes === 300) limits.fiveHour = window;
    if (minutes === 10_080) limits.weekly = window;
  }
  return Object.keys(limits).length ? limits : undefined;
}

/**
 * GPT through the owner's ChatGPT login, using pi-ai's OpenAI Codex provider.
 *
 * ADR-0016 requires that the model is given no tools. Clio builds the request
 * itself and never passes tools; `onPayload` refuses any request body that
 * still carries them, and a reply that asks for a tool is treated as failed.
 */
export class CodexProvider implements ModelProvider {
  readonly #credentials: SecretFile;
  readonly #provider: ReturnType<typeof codexProvider>;
  readonly #models: ReturnType<typeof createModels>;
  readonly #agent: Agent | ProxyAgent;
  readonly #fetch: typeof fetch;
  #login: ActiveLogin | undefined;
  #writes: Promise<unknown> = Promise.resolve();
  #rateLimits: RateLimits | undefined;

  constructor(options: Options) {
    this.#credentials = options.credentials;
    this.#agent = options.proxy ? new ProxyAgent(options.proxy) : new Agent();
    this.#provider = codexProvider(options.oauth);
    // pi-ai reads the login from this store and refreshes it under `modify`.
    this.#models = createModels({ credentials: this.#store() });
    this.#models.setProvider(this.#provider);
    const transport = options.transport ?? fetch;
    this.#fetch = (input, init) => {
      const url = new URL(input instanceof Request ? input.url : input);
      if (url.href !== responsesUrl) throw new Error("Unexpected ChatGPT endpoint.");
      const direct = { ...init, redirect: "error" as const, dispatcher: this.#agent };
      return transport(input, direct);
    };
  }

  get models(): readonly string[] {
    return this.#provider.getModels().map(({ id }) => id);
  }

  #read(): OAuthCredential | undefined {
    const text = this.#credentials.read();
    if (!text) return undefined;
    const value = JSON.parse(text) as Partial<OAuthCredential>;
    if (typeof value.access !== "string" || typeof value.refresh !== "string" || typeof value.expires !== "number") {
      throw new Error("Invalid ChatGPT login file.");
    }
    return { ...value, type: "oauth" } as OAuthCredential;
  }

  #save(credential: OAuthCredential): void {
    this.#credentials.write(JSON.stringify(credential));
  }

  /** Runs credential writes one at a time (login, refresh, logout). */
  #serial<T>(task: () => Promise<T>): Promise<T> {
    const run = this.#writes.then(task, task);
    this.#writes = run.catch(() => {});
    return run;
  }

  #store(): CredentialStore {
    const only = (id: string) => {
      if (id !== providerId) throw new Error("Unexpected credential provider.");
    };
    return {
      read: async (id) => (only(id), this.#read()),
      list: async () => this.#read() ? [{ providerId, type: "oauth" as const }] : [],
      modify: (id, change) => this.#serial(async () => {
        only(id);
        const next: Credential | undefined = await change(this.#read());
        if (next) {
          if (next.type !== "oauth") throw new Error("Unexpected ChatGPT credential.");
          this.#save(next);
        }
        return this.#read();
      }),
      delete: (id) => this.#serial(async () => {
        only(id);
        this.#credentials.remove();
      }),
    };
  }

  async status(): Promise<CodexStatus> {
    try {
      if (!this.#read()) return { login: "signed_out" };
      return { login: "signed_in", ...(this.#rateLimits && { rateLimits: this.#rateLimits }) };
    } catch {
      return { login: "unavailable" };
    }
  }

  pendingLogin(deviceId: string): Challenge | undefined {
    return this.#login?.deviceId === deviceId ? this.#login.challenge : undefined;
  }

  async startLogin(loginId: string, deviceId: string, emit: EmitLogin, signal: AbortSignal): Promise<LoginFailure | undefined> {
    if (this.#login) return "codex_login_in_progress";
    const login: ActiveLogin = { deviceId, loginId, controller: new AbortController(), emit };
    this.#login = login;
    const { promise: shown, resolve: show } = Promise.withResolvers<boolean>();
    const onAbort = () => show(false);
    signal.addEventListener("abort", onAbort, { once: true });

    const interaction: ProviderAuthInteraction = {
      signal: login.controller.signal,
      // pi-ai asks for the method first; the phone can only do the device-code flow.
      prompt: async (request) => {
        if (request.type === "select" && request.options.some(({ id }) => id === "device_code")) return "device_code";
        throw new Error("Unsupported ChatGPT login prompt.");
      },
      notify: (event) => {
        if (event.type !== "device_code" || login.challenge || this.#login !== login) return;
        if (event.verificationUri !== verificationUrl || !userCode.test(event.userCode)) return;
        login.challenge = { type: "models.codex.login", loginId, status: "pending", verificationUrl, userCode: event.userCode };
        emit(login.challenge, deviceId);
        show(true);
      },
    };

    const oauth = this.#provider.auth.oauth!;
    const finished = oauth.login(interaction).then(
      async (credential) => {
        await this.#serial(async () => this.#save(credential));
        this.#rateLimits = undefined;
        return "succeeded" as const;
      },
      () => login.controller.signal.aborted ? "cancelled" as const : "codex_login_failed" as const,
    ).then((outcome) => {
      show(false);
      this.#finishLogin(login, outcome);
    });
    void finished;

    try {
      if (await shown) return undefined;
    } finally {
      signal.removeEventListener("abort", onAbort);
    }
    // No code was shown: the flow failed (already pushed) or the command was abandoned.
    if (this.#login === login) login.controller.abort();
    return "codex_login_failed";
  }

  async cancelLogin(deviceId: string): Promise<LoginFailure | undefined> {
    const login = this.#login;
    if (!login || login.deviceId !== deviceId) return "codex_login_not_found";
    login.controller.abort();
    this.#finishLogin(login, "cancelled");
    return undefined;
  }

  async logout(): Promise<LoginFailure | undefined> {
    if (this.#login) this.#finishLogin(this.#login, "cancelled", true);
    try {
      await this.#serial(async () => this.#credentials.remove());
    } catch {
      return "codex_unavailable";
    }
    this.#rateLimits = undefined;
    return undefined;
  }

  revoke(deviceId: string): void {
    if (this.#login?.deviceId === deviceId) this.#finishLogin(this.#login, "cancelled", true);
  }

  close(): void {
    if (this.#login) this.#finishLogin(this.#login, "cancelled", true);
  }

  #finishLogin(login: ActiveLogin, outcome: "succeeded" | "cancelled" | "codex_login_failed", abort = false): void {
    if (this.#login !== login) return;
    this.#login = undefined;
    if (abort) login.controller.abort();
    const fields = { type: "models.codex.login" as const, loginId: login.loginId };
    login.emit(outcome === "codex_login_failed"
      ? { ...fields, status: "failed", reason: outcome }
      : { ...fields, status: outcome }, login.deviceId);
  }

  async stream(request: ModelRequest, onText: (text: string) => void): Promise<ModelResult> {
    try {
      if (!this.#read()) return { status: "failed", reason: "signed_out" };
    } catch {
      return { status: "failed", reason: "unavailable" };
    }
    const model = this.#provider.getModels().find(({ id }) => id === (request.model ?? DEFAULT_CODEX_MODEL));
    if (!model) return { status: "failed", reason: "unavailable" };

    const messages: Message[] = request.messages.map(({ role, content, timestamp }) => {
      if (role === "user") return { role, content, timestamp };
      return {
        role, content: [{ type: "text", text: content }], timestamp, api: model.api,
        provider: model.provider, model: model.id, stopReason: "stop",
        usage: {
          input: 0, output: 0, cacheRead: 0, cacheWrite: 0, totalTokens: 0,
          cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
        },
      };
    });
    const stream = this.#models.streamSimple(model, { systemPrompt: request.systemPrompt, messages }, {
      signal: request.signal,
      fetch: this.#fetch,
      // SSE goes through the guarded fetch above; the WebSocket transport would not.
      transport: "sse",
      maxTokens: request.purpose === "memory" ? 512 : 4_096,
      maxRetries: 0,
      onPayload: (payload) => {
        if (!payload || typeof payload !== "object") throw new Error("Unexpected ChatGPT request.");
        const tools = (payload as { tools?: unknown }).tools;
        if (tools !== undefined && !(Array.isArray(tools) && tools.length === 0)) {
          throw new Error("Refusing to send tools to ChatGPT.");
        }
        return undefined;
      },
      onResponse: (response) => {
        const limits = rateLimitsFromHeaders(response.headers, Date.now());
        if (limits) this.#rateLimits = limits;
      },
    });

    for await (const event of stream) {
      if (event.type === "text_delta") onText(event.delta);
    }
    const result = await stream.result();
    const usage = counts(result.usage);
    if (result.stopReason === "stop" && !result.content.some((part) => part.type === "toolCall")) {
      return { status: "completed", usage };
    }
    const incomplete = result.stopReason === "toolUse" || result.stopReason === "length";
    return { status: "failed", reason: incomplete ? "incomplete" : "unavailable", usage };
  }
}
