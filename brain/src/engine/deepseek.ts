import { Agent } from "undici";
import { createModels } from "@earendil-works/pi-ai/models";
import { deepseekProvider } from "@earendil-works/pi-ai/providers/deepseek";
import type { Message, Usage } from "@earendil-works/pi-ai";
import type { ModelProvider, ModelRequest, ModelResult, TokenUsage } from "./provider.ts";

const origin = "https://api.deepseek.com";
export const DEFAULT_DEEPSEEK_MODEL = "deepseek-flash";
export type KeyVerification =
  | "valid"
  | "key_rejected"
  | "key_verification_rate_limited"
  | "key_verification_unavailable";

function counts(usage: Usage): TokenUsage {
  return {
    input: usage.input,
    output: usage.output,
    cacheRead: usage.cacheRead,
    cacheWrite: usage.cacheWrite,
    total: usage.totalTokens,
  };
}

export class DeepSeekProvider implements ModelProvider {
  readonly #key: () => string | undefined;
  readonly #models = createModels();
  readonly #provider = deepseekProvider();
  readonly #agent = new Agent();
  readonly #fetch: typeof fetch;

  constructor(key: string | undefined | (() => string | undefined), transport: typeof fetch = fetch) {
    this.#key = typeof key === "function" ? key : () => key?.trim();
    this.#models.setProvider(this.#provider);
    this.#fetch = (input, init) => {
      const url = new URL(input instanceof Request ? input.url : input);
      if (url.origin !== origin || url.username || url.password || url.search || url.hash
        || (url.pathname !== "/chat/completions" && url.pathname !== "/models")) {
        throw new Error("Unexpected DeepSeek endpoint.");
      }
      const direct = { ...init, redirect: "error" as const, dispatcher: this.#agent };
      return transport(input, direct);
    };
  }

  get models(): readonly string[] {
    return this.#provider.getModels().map(({ id }) => id);
  }

  async verifyKey(key: string, signal: AbortSignal): Promise<KeyVerification> {
    try {
      const response = await this.#fetch(`${origin}/models`, {
        method: "GET", headers: { Authorization: `Bearer ${key}` }, signal,
      });
      void response.body?.cancel().catch(() => {});
      if (response.status === 200) return "valid";
      if (response.status === 401 || response.status === 403) return "key_rejected";
      if (response.status === 429) return "key_verification_rate_limited";
    } catch {
      // Never surface the upstream body, request headers, or transport errors.
    }
    return "key_verification_unavailable";
  }

  async stream(request: ModelRequest, onText: (text: string) => void): Promise<ModelResult> {
    const key = this.#key();
    if (!key) return { status: "failed", reason: "missing_key" };
    const model = this.#provider.getModels().find(({ id }) => id === (request.model ?? DEFAULT_DEEPSEEK_MODEL));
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
    const isMemory = request.purpose === "memory";
    const stream = this.#models.streamSimple(model, { systemPrompt: request.systemPrompt, messages }, {
      apiKey: key,
      signal: request.signal,
      fetch: this.#fetch,
      maxTokens: isMemory ? 512 : 4_096,
      maxRetries: 0,
      onPayload: (payload) => isMemory && payload && typeof payload === "object"
        ? { ...payload, response_format: { type: "json_object" } }
        : payload,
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
