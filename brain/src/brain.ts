import { createHash, randomUUID, timingSafeEqual } from "node:crypto";
import type { BrainEvent, Command, Memory, Message, NodeState, Receipt, ServerMessage } from "@clio/protocol";
import { DEFAULT_ASSISTANT } from "./assistants.ts";
import type { AssistantProfile } from "./assistants.ts";
import type { ModelRequest, ModelResult } from "./engine/provider.ts";
import { explicitMemory, extractFacts, extractionPrompt } from "./memory.ts";
import type { ModelCommand, ModelSelection, ModelSettings } from "./models.ts";
import { systemPrompt, userTimePrefix } from "./prompt.ts";
import type { BrainStore } from "./storage/store.ts";

export const RESTART_REASON = "重启中断";
const MAX_REPLY_LENGTH = 32_768;
const providerNames = { deepseek: "DeepSeek", codex: "ChatGPT" } as const;

function failureReason(provider: keyof typeof providerNames, reason: "unavailable" | "incomplete" | "missing_key" | "signed_out"): string {
  const name = providerNames[provider];
  switch (reason) {
    case "missing_key": return `请在 App 的模型设置中填写 ${name} 密钥`;
    case "signed_out": return `请在 App 的模型设置中登录 ${name}`;
    case "unavailable": return `${name} 暂时无法完成回复`;
    case "incomplete": return `${name} 的回复未完成`;
  }
}

type PushMessage = Extract<ServerMessage, { type: "event" | "delta" | "snapshot" | "models.codex.login" }>;
type StopCommand = Extract<Command, { type: "stop" }>;
type MemoryCommand = Extract<Command, { type: `memory.${string}` }>;

interface Turn {
  message: Message;
  user: Message;
  assistantId: string;
  profile: AssistantProfile;
  selection: ModelSelection;
  controller: AbortController;
  text: string;
}

interface Outcome {
  receipt: Receipt;
  events?: BrainEvent[];
  start?: Turn;
  stop?: string;
}

interface BrainOptions {
  store: BrainStore;
  models: ModelSettings;
  assistants: ReadonlyMap<string, AssistantProfile>;
  publish: (message: PushMessage, deviceId?: string) => void;
  fatal: () => void;
  timeZone: string;
  now?: () => number;
}

function isModelCommand(command: Command): command is ModelCommand {
  return command.type.startsWith("models.");
}

export class Brain {
  readonly #options: BrainOptions;
  readonly #store: BrainStore;
  readonly #now: () => number;
  readonly #turns = new Map<string, Turn>();
  readonly #background = new AbortController();
  readonly #pendingModelCommands = new Map<string, { digest: Buffer; receipt: Promise<Receipt> }>();
  #modelWrites: Promise<void> = Promise.resolve();

  constructor(options: BrainOptions) {
    this.#options = options;
    this.#store = options.store;
    this.#now = options.now ?? Date.now;
    this.#store.transaction(() => {
      if (this.#store.node().role === "primary") this.#initializePrimary();
    });
  }

  #initializePrimary(): void {
    for (const id of this.#options.assistants.keys()) this.#store.registerAssistant(id);
    const at = this.#now();
    for (const message of this.#store.generatingMessages()) {
      this.#store.finishMessage(message, "failed", "", at, RESTART_REASON);
      this.#store.appendEvent(at, {
        kind: "message.failed", messageId: message.id, sessionId: message.sessionId, text: "", reason: RESTART_REASON,
      });
    }
  }

  promote(): NodeState {
    const node = this.#store.transaction(() => {
      const wasStandby = this.#store.node().role === "standby";
      const node = this.#store.promote();
      if (wasStandby) this.#initializePrimary();
      return node;
    });
    this.#options.models.codex.close();
    return node;
  }

  async shutdown(): Promise<void> {
    this.#background.abort();
    this.#options.models.codex.close();
    for (const turn of this.#turns.values()) turn.controller.abort();
    this.#turns.clear();
    await this.#modelWrites;
  }

  snapshots(): Extract<PushMessage, { type: "snapshot" }>[] {
    return [...this.#turns.values()].map(({ message, text }) => ({ type: "snapshot", messageId: message.id, text }));
  }

  async command(command: Command, deviceId: string, sendReceipt: (receipt: Receipt) => void): Promise<void> {
    const digest = createHash("sha256").update(JSON.stringify(command)).digest();
    const pending = this.#pendingModelCommands.get(command.id);
    if (pending) {
      return sendReceipt(timingSafeEqual(pending.digest, digest)
        ? this.#duplicate(await pending.receipt)
        : this.#rejected(command, "id_conflict"));
    }
    const node = this.#store.node();
    if (isModelCommand(command) && node.role === "primary" && !this.#store.receipt(command.id)) {
      const receipt = this.#modelWrites.then(async () => {
        const outcome = await this.#changeModels(command, digest, deviceId, node.epoch);
        this.#deliver(outcome, sendReceipt);
        return outcome.receipt;
      });
      this.#pendingModelCommands.set(command.id, { digest, receipt });
      this.#modelWrites = receipt.then(() => {}, () => {});
      try {
        await receipt;
      } finally {
        this.#pendingModelCommands.delete(command.id);
      }
      return;
    }

    const outcome = this.#commit(command, digest, () => {
      const at = this.#now();
      if (command.type === "send") return this.#send(command, at);
      if (command.type === "stop") return this.#stop(command, at);
      if (isModelCommand(command)) throw new Error("Model commands require the settings queue.");
      return this.#changeMemory(command, at);
    });
    this.#deliver(outcome, sendReceipt);
  }

  #duplicate(receipt: Receipt): Receipt {
    return receipt.status === "accepted" ? { ...receipt, status: "duplicate" } : receipt;
  }

  #commit(command: Command, digest: Buffer, apply: () => Outcome): Outcome {
    return this.#store.transaction(() => {
      const stored = this.#store.receipt(command.id);
      if (stored) {
        const receipt = timingSafeEqual(stored.commandHash, digest)
          ? this.#duplicate(stored.receipt) : this.#rejected(command, "id_conflict");
        return { receipt };
      }
      const result = this.#store.node().role === "primary"
        ? apply() : { receipt: this.#rejected(command, "not_primary") };
      this.#store.saveReceipt(digest, result.receipt);
      return result;
    });
  }

  #modelWriteRejection(deviceId: string, epoch: number): Receipt["reason"] {
    const node = this.#store.node();
    if (node.role !== "primary" || node.epoch !== epoch) return "not_primary";
    return this.#store.deviceTokenHash(deviceId) ? undefined : "device_revoked";
  }

  async #changeModels(command: ModelCommand, digest: Buffer, deviceId: string, epoch: number): Promise<Outcome> {
    const signal = this.#background.signal;
    signal.throwIfAborted();
    let reason = this.#modelWriteRejection(deviceId, epoch);
    if (command.type === "models.setDefault" && command.assistantId && !this.#options.assistants.has(command.assistantId)) {
      reason ??= "assistant_not_found";
    }
    if (!reason) {
      reason = await this.#options.models.prepare(command, deviceId, signal, (event, target) => {
        if (signal.aborted) return;
        try {
          if (!this.#modelWriteRejection(target, epoch)) this.#options.publish(event, target);
        } catch {
          this.#options.fatal();
        }
      });
    }
    signal.throwIfAborted();
    return this.#commit(command, digest, () => {
      const rejected = this.#modelWriteRejection(deviceId, epoch) ?? reason;
      if (rejected) return { receipt: this.#rejected(command, rejected) };
      const events = this.#options.models.apply(command, this.#now());
      return { receipt: this.#accepted(command, events), events };
    });
  }

  #deliver(outcome: Outcome, sendReceipt: (receipt: Receipt) => void): void {
    if (outcome.stop) {
      const turn = this.#turns.get(outcome.stop);
      this.#turns.delete(outcome.stop);
      turn?.controller.abort();
    }
    sendReceipt(outcome.receipt);
    for (const event of outcome.events ?? []) this.#options.publish(event);
    if (outcome.start) {
      const turn = outcome.start;
      this.#turns.set(turn.message.id, turn);
      void this.#run(turn).catch(this.#options.fatal);
    }
  }

  #rejected(command: Command, reason: NonNullable<Receipt["reason"]>): Receipt {
    return { type: "receipt", id: command.id, status: "rejected", reason };
  }

  #accepted(command: Command, events: BrainEvent[], result: Pick<Receipt, "sessionId" | "messageId"> = {}): Receipt {
    const last = events.at(-1);
    return { type: "receipt", id: command.id, status: "accepted", ...result, ...(last && { seq: last.seq }) };
  }

  #send(command: Extract<Command, { type: "send" }>, at: number): Outcome {
    const current = command.sessionId ? this.#store.session(command.sessionId) : undefined;
    if (command.sessionId && !current) return { receipt: this.#rejected(command, "session_not_found") };
    if (current && command.assistantId && current.assistantId !== command.assistantId) {
      return { receipt: this.#rejected(command, "assistant_mismatch") };
    }
    const assistantId = current?.assistantId ?? command.assistantId ?? DEFAULT_ASSISTANT;
    const profile = this.#options.assistants.get(assistantId);
    if (!profile) return { receipt: this.#rejected(command, "assistant_not_found") };
    if (current && this.#store.activeMessage(current.id)) {
      return { receipt: this.#rejected(command, "session_busy") };
    }
    const pinned = current && (current.provider ?? "deepseek");
    if (pinned && command.provider && pinned !== command.provider) {
      return { receipt: this.#rejected(command, "provider_mismatch") };
    }
    const selection = this.#options.models.select(assistantId, pinned ?? command.provider);

    const events: BrainEvent[] = [];
    const session = current ?? { id: randomUUID(), assistantId, provider: selection.provider, createdAt: at, updatedAt: at };
    if (!current) {
      this.#store.createSession(session);
      events.push(this.#store.appendEvent(at, { kind: "session.created", session }));
    }

    const user: Message = {
      id: randomUUID(), sessionId: session.id, role: "user", status: "completed", text: command.text,
      createdAt: at, finishedAt: at, reason: null,
    };
    const message: Message = {
      id: randomUUID(), sessionId: session.id, role: "assistant", status: "generating", text: "",
      createdAt: at, finishedAt: null, reason: null,
    };
    const userEvent = this.#store.appendEvent(at, { kind: "message.created", message: user });
    const prefix = userTimePrefix(at, current?.updatedAt, this.#options.timeZone);
    this.#store.createMessage(user, userEvent.seq, prefix);
    events.push(userEvent);

    const replyEvent = this.#store.appendEvent(at, { kind: "message.created", message });
    this.#store.createMessage(message, replyEvent.seq);
    events.push(replyEvent);

    const remembered = explicitMemory(command.text);
    if (remembered) {
      const event = this.#remember(assistantId, user.id, remembered, "confirmed", at);
      if (event) events.push(event);
    }

    return {
      receipt: this.#accepted(command, events, { sessionId: session.id, messageId: message.id }),
      events,
      start: { message, user, assistantId, profile, selection, controller: new AbortController(), text: "" },
    };
  }

  #stop(command: StopCommand, at: number): Outcome {
    const message = this.#store.activeMessage(command.sessionId);
    if (!message) return { receipt: this.#rejected(command, "no_active_turn") };
    const text = this.#turns.get(message.id)?.text ?? "";
    this.#store.finishMessage(message, "stopped", text, at, null);
    const events = [this.#store.appendEvent(at, {
      kind: "turn.stopped", messageId: message.id, sessionId: message.sessionId, text,
    })];
    return { receipt: this.#accepted(command, events, { sessionId: message.sessionId, messageId: message.id }), events, stop: message.id };
  }

  #remember(assistantId: string, sourceMessageId: string, text: string, status: Memory["status"], at: number): BrainEvent | undefined {
    const existing = this.#store.memoryByText(assistantId, text);
    if (existing) {
      if (status === "proposed" || existing.status === "confirmed") return undefined;
      this.#store.confirmMemory(existing.id, at, sourceMessageId);
      return this.#store.appendEvent(at, { kind: "memory.changed", memoryId: existing.id, assistantId, status, action: "confirmed" });
    }
    const id = randomUUID();
    this.#store.insertMemory({ id, assistantId, text, status, sourceMessageId, createdAt: at, updatedAt: at });
    if (status === "proposed") {
      return this.#store.appendEvent(at, { kind: "memory.proposed", memoryId: id, assistantId, status });
    }
    return this.#store.appendEvent(at, { kind: "memory.changed", memoryId: id, assistantId, status, action: "created" });
  }

  #changeMemory(command: MemoryCommand, at: number): Outcome {
    const memory = this.#store.memory(command.memoryId);
    if (!memory) return { receipt: this.#rejected(command, "memory_not_found") };
    let status = memory.status;
    let action: "confirmed" | "updated" | "deleted";
    switch (command.type) {
      case "memory.confirm":
        if (memory.status === "confirmed") return { receipt: this.#accepted(command, []) };
        this.#store.confirmMemory(memory.id, at);
        status = "confirmed";
        action = "confirmed";
        break;
      case "memory.update": {
        const text = command.text.trim();
        if (text === memory.text) return { receipt: this.#accepted(command, []) };
        if (this.#store.memoryByText(memory.assistantId, text)) {
          return { receipt: this.#rejected(command, "memory_conflict") };
        }
        this.#store.updateMemory(memory.id, text, at);
        action = "updated";
        break;
      }
      case "memory.delete":
        this.#store.deleteMemory(memory.id);
        action = "deleted";
        break;
    }
    const events = [this.#store.appendEvent(at, {
      kind: "memory.changed", memoryId: memory.id, assistantId: memory.assistantId, status, action,
    })];
    return { receipt: this.#accepted(command, events), events };
  }

  async #call(selection: ModelSelection, request: ModelRequest, onText: (text: string) => void): Promise<ModelResult> {
    const { deepSeek, codex } = this.#options.models;
    const provider = selection.provider === "deepseek" ? deepSeek : codex;
    try {
      return await provider.stream({ ...request, model: selection.model }, onText);
    } catch {
      return { status: "failed", reason: "unavailable" };
    }
  }

  async #run(turn: Turn): Promise<void> {
    const prefix = systemPrompt(turn.profile, this.#store.confirmedMemories(turn.assistantId));
    const signal = AbortSignal.any([turn.controller.signal, AbortSignal.timeout(180_000)]);
    const result = await this.#call(turn.selection, {
      purpose: "chat",
      systemPrompt: prefix,
      messages: this.#store.modelHistory(turn.message.sessionId),
      signal,
    }, (chunk) => {
      if (signal.aborted || !chunk) return;
      const offset = turn.text.length;
      const text = chunk.slice(0, MAX_REPLY_LENGTH - offset).toWellFormed();
      if (text) {
        turn.text += text;
        this.#options.publish({ type: "delta", messageId: turn.message.id, offset, text });
      }
      if (chunk.length > text.length) turn.controller.abort();
    });

    if (!this.#turns.has(turn.message.id)) {
      if (!this.#background.signal.aborted && result.usage) {
        this.#store.recordUsage(turn.message.id, "chat", result.usage);
      }
      return;
    }

    const complete = !signal.aborted && result.status === "completed" && !!turn.text.trim();
    const reason = failureReason(turn.selection.provider, result.status === "failed" ? result.reason : "incomplete");
    const { id: messageId, sessionId } = turn.message;
    const at = this.#now();
    const event = this.#store.transaction(() => {
      if (result.usage) this.#store.recordUsage(messageId, "chat", result.usage);
      this.#store.finishMessage(turn.message, complete ? "completed" : "failed", turn.text, at, complete ? null : reason);
      return complete
        ? this.#store.appendEvent(at, { kind: "message.completed", messageId, sessionId, text: turn.text })
        : this.#store.appendEvent(at, { kind: "message.failed", messageId, sessionId, text: turn.text, reason });
    });
    this.#turns.delete(messageId);
    this.#options.publish(event);
    if (complete) await this.#propose(turn);
  }

  async #propose(turn: Turn): Promise<void> {
    let output = "";
    const signal = AbortSignal.any([this.#background.signal, AbortSignal.timeout(30_000)]);
    const result = await this.#call(turn.selection, {
      purpose: "memory",
      systemPrompt: extractionPrompt,
      messages: [{ role: "user", content: turn.user.text, timestamp: turn.user.createdAt }],
      signal,
    }, (chunk) => {
      output += chunk.slice(0, Math.max(0, 4_096 - output.length));
    });
    if (this.#background.signal.aborted) return;

    const facts = result.status === "completed" && !signal.aborted
      ? extractFacts(output, turn.user.text, explicitMemory(turn.user.text))
      : [];
    if (facts.length === 0 && !result.usage) return;
    const events = this.#store.transaction(() => {
      if (result.usage) this.#store.recordUsage(turn.message.id, "memory", result.usage);
      const pending: BrainEvent[] = [];
      const at = this.#now();
      for (const fact of facts) {
        const event = this.#remember(turn.assistantId, turn.user.id, fact, "proposed", at);
        if (event) pending.push(event);
      }
      return pending;
    });
    for (const event of events) this.#options.publish(event);
  }
}
