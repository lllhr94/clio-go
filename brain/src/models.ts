import type { BrainEvent, CodexLogin, Command, ModelDefault, ModelKeyStatus, ModelProviderId, Receipt, ServerMessage } from "@clio/protocol";
import { CodexProvider, DEFAULT_CODEX_MODEL } from "./engine/codex.ts";
import type { CodexOAuth } from "./engine/codex.ts";
import { DEFAULT_DEEPSEEK_MODEL, DeepSeekProvider } from "./engine/deepseek.ts";
import type { ModelProvider } from "./engine/provider.ts";
import { ModelKeyCipher, SecretFile } from "./storage/model-key.ts";
import type { BrainStore } from "./storage/store.ts";

type DeepSeekModel = ModelProvider & Pick<DeepSeekProvider, "verifyKey" | "models">;
export type ModelCommand = Extract<Command, { type: `models.${string}` }>;
export type ModelSelection = Pick<ModelDefault, "provider"> & { model?: string };
type Rejection = NonNullable<Receipt["reason"]>;

interface Options {
  store: BrainStore;
  keyFile: string;
  /** Encrypted ChatGPT login; lives next to `keyFile`, never in the database. */
  codexLoginFile: string;
  legacyKey?: string;
  codexOAuth?: CodexOAuth;
  codexTransport?: typeof fetch;
  codexProxy?: string;
  deepSeek?: DeepSeekModel;
  deepSeekTransport?: typeof fetch;
}

const builtInDefault = { provider: "deepseek", model: DEFAULT_DEEPSEEK_MODEL } as const;
const fullKey = /^sk-[a-zA-Z0-9_-]{16,}$/;

export class ModelSettings {
  readonly #store: BrainStore;
  readonly #legacyKey: string | undefined;
  readonly #cipher: ModelKeyCipher;
  readonly deepSeek: DeepSeekModel;
  readonly codex: CodexProvider;

  constructor(options: Options) {
    this.#store = options.store;
    this.#legacyKey = options.legacyKey?.trim() || undefined;
    this.#cipher = new ModelKeyCipher(options.keyFile);
    this.deepSeek = options.deepSeek ?? new DeepSeekProvider(() => {
      const bytes = this.#store.encryptedModelKey();
      return bytes ? this.#cipher.decrypt(bytes) : this.#legacyKey;
    }, options.deepSeekTransport);
    this.codex = new CodexProvider({
      credentials: new SecretFile(options.codexLoginFile, new ModelKeyCipher(options.keyFile, "clio-brain:login:chatgpt:v1")),
      oauth: options.codexOAuth,
      transport: options.codexTransport,
      proxy: options.codexProxy,
    });
  }

  #keyStatus(): ModelKeyStatus {
    const tail = this.#legacyKey && this.#legacyKey.length > 4 ? this.#legacyKey.slice(-4) : "";
    return this.#store.modelKeyStatus() ?? {
      isSet: !!this.#legacyKey,
      last4: /^[a-zA-Z0-9_-]{4}$/.test(tail) ? tail : null,
      setAt: null,
      lastVerification: null,
    };
  }

  #defaults(): ModelDefault[] {
    const defaults = this.#store.modelDefaults();
    if (!defaults.some(({ assistantId }) => assistantId === undefined)) defaults.unshift(builtInDefault);
    return defaults;
  }

  select(assistantId: string, preferred?: ModelProviderId): ModelSelection {
    const defaults = this.#defaults();
    const assistant = defaults.find((entry) => entry.assistantId === assistantId);
    const global = defaults.find((entry) => entry.assistantId === undefined)!;
    const provider = preferred ?? assistant?.provider ?? global.provider;
    const model = [assistant, global, builtInDefault].find((entry) => entry?.provider === provider)?.model
      ?? (provider === "codex" ? DEFAULT_CODEX_MODEL : undefined);
    return { provider, model };
  }

  async list(): Promise<Extract<ServerMessage, { type: "models.list" }>> {
    const defaults = this.#defaults();
    const key = this.#keyStatus();
    const codex = this.#store.node().role === "primary" ? await this.codex.status() : { login: "unavailable" as const };
    return {
      type: "models.list",
      defaults,
      providers: [
        { provider: "deepseek", chatAvailable: true, models: [...this.deepSeek.models], key },
        { provider: "codex", chatAvailable: true, models: [...this.codex.models], ...codex },
      ],
    };
  }

  async prepare(
    command: ModelCommand, deviceId: string, signal: AbortSignal, emit: (event: CodexLogin, deviceId: string) => void,
  ): Promise<Rejection | undefined> {
    switch (command.type) {
      case "models.setKey": {
        if (command.provider !== "deepseek") return "key_not_supported";
        const key = command.apiKey.trim();
        if (!fullKey.test(key) || /^sk-[xX]{4}/.test(key)) return "invalid_api_key";
        const status = await this.deepSeek.verifyKey(key, AbortSignal.any([signal, AbortSignal.timeout(8_000)]));
        return status === "valid" ? undefined : status;
      }
      case "models.removeKey":
        return command.provider === "deepseek" ? undefined : "key_not_supported";
      case "models.setDefault":
        return (command.provider === "codex" ? this.codex.models : this.deepSeek.models).includes(command.model)
          ? undefined : "model_not_found";
      case "models.codex.login.start":
        return this.codex.startLogin(command.id, deviceId, emit, signal);
      case "models.codex.login.cancel":
        return this.codex.cancelLogin(deviceId);
      case "models.codex.logout":
        return this.codex.logout();
    }
  }

  apply(command: ModelCommand, at: number): BrainEvent[] {
    switch (command.type) {
      case "models.setKey": {
        const key = command.apiKey.trim();
        this.#store.saveModelKey(this.#cipher.encrypt(key), key.slice(-4), at);
        break;
      }
      case "models.removeKey":
        if (!this.#store.removeModelKey()) return [];
        break;
      case "models.setDefault": {
        const { assistantId, provider, model } = command;
        const selection = { ...(assistantId && { assistantId }), provider, model };
        this.#store.saveModelDefault(selection);
        return [this.#store.appendEvent(at, { kind: "models.default.changed", selection })];
      }
      default:
        return [];
    }
    return [this.#store.appendEvent(at, { kind: "models.key.changed", provider: "deepseek", key: this.#keyStatus() })];
  }
}
