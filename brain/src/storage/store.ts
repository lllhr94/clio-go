import { randomUUID } from "node:crypto";
import { DatabaseSync } from "node:sqlite";
import type { SQLInputValue } from "node:sqlite";
import { eventSchema, receiptSchema } from "@clio/protocol";
import type { BrainEvent, Memory, Message, ModelDefault, ModelKeyStatus, NodeState, Receipt, Session } from "@clio/protocol";
import type { ModelMessage, TokenUsage } from "../engine/provider.ts";
import { APPLICATION_ID, migrations } from "./schema.ts";

export type EventData<T = BrainEvent> = T extends BrainEvent ? Omit<T, "type" | "seq" | "at"> : never;
type StoredMessage = Message & { seq: number };
type StoredReceipt = { commandHash: Uint8Array; receipt: Receipt };
export type Device = { id: string; name: string; createdAt: number; revokedAt: number | null };

const sessionColumns = "id, assistant_id AS assistantId, provider, created_at AS createdAt, updated_at AS updatedAt";
const messageColumns = `id, session_id AS sessionId, created_seq AS seq, role, status, text,
  created_at AS createdAt, finished_at AS finishedAt, reason`;
const memoryColumns = `id, assistant_id AS assistantId, text, status, source_message_id AS sourceMessageId,
  created_at AS createdAt, updated_at AS updatedAt`;

export class BrainStore {
  readonly #db: DatabaseSync;

  constructor(filename: string) {
    this.#db = new DatabaseSync(filename, { timeout: 1_000, allowExtension: false });
    try {
      this.#migrate();
      this.#db.exec("PRAGMA journal_mode = WAL; PRAGMA synchronous = FULL;");
    } catch (error) {
      this.#db.close();
      throw error;
    }
  }

  close(): void {
    this.#db.close();
  }

  transaction<T>(operation: () => T): T {
    this.#db.exec("BEGIN IMMEDIATE");
    try {
      const result = operation();
      this.#db.exec("COMMIT");
      return result;
    } catch (error) {
      if (this.#db.isTransaction) this.#db.exec("ROLLBACK");
      throw error;
    }
  }

  #migrate(): void {
    this.transaction(() => {
      const { application_id } = this.#get<{ application_id: number }>("PRAGMA application_id")!;
      const { user_version } = this.#get<{ user_version: number }>("PRAGMA user_version")!;
      if (application_id !== APPLICATION_ID) {
        const occupied = this.#get("SELECT 1 FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*' LIMIT 1");
        if (application_id !== 0 || user_version !== 0 || occupied) {
          throw new Error("The database does not belong to Clio Brain.");
        }
        this.#db.exec(`PRAGMA application_id = ${APPLICATION_ID}`);
      }
      if (user_version > migrations.length) throw new Error("The database requires a newer Clio Brain.");
      for (const migration of migrations) {
        if (migration.version <= user_version) continue;
        this.#db.exec(migration.sql);
        this.#db.exec(`PRAGMA user_version = ${migration.version}`);
      }
      if (user_version === 0) {
        this.#db.prepare("INSERT INTO nodes VALUES (1, ?, 0, 'standby')").run(randomUUID());
      }
    });
  }

  #get<T>(sql: string, ...args: SQLInputValue[]): T | undefined {
    return this.#db.prepare(sql).get(...args) as T | undefined;
  }

  #all<T>(sql: string, ...args: SQLInputValue[]): T[] {
    return this.#db.prepare(sql).all(...args) as T[];
  }

  node(): NodeState {
    return this.#get<NodeState>("SELECT node_id AS nodeId, epoch, role FROM nodes WHERE local = 1")!;
  }

  promote(): NodeState {
    this.#db.exec("UPDATE nodes SET epoch = epoch + 1, role = 'primary' WHERE local = 1");
    return this.node();
  }

  receipt(id: string): StoredReceipt | undefined {
    const row = this.#get<{ commandHash: Uint8Array; payload: string }>(
      "SELECT command_hash AS commandHash, payload FROM receipts WHERE id = ?", id,
    );
    if (!row) return undefined;
    return { commandHash: row.commandHash, receipt: receiptSchema.parse(JSON.parse(row.payload)) };
  }

  saveReceipt(commandHash: Uint8Array, receipt: Receipt): void {
    this.#db.prepare("INSERT INTO receipts VALUES (?, ?, ?)").run(receipt.id, commandHash, JSON.stringify(receipt));
  }

  appendEvent(at: number, data: EventData): BrainEvent {
    const result = this.#db.prepare("INSERT INTO events (at, payload) VALUES (?, ?)").run(at, JSON.stringify(data));
    return { ...data, type: "event", seq: Number(result.lastInsertRowid), at };
  }

  latestSeq(): number {
    return this.#get<{ seq: number }>("SELECT COALESCE(MAX(seq), 0) AS seq FROM events")!.seq;
  }

  eventsAfter(seq: number, limit: number): BrainEvent[] {
    return this.#all<{ seq: number; at: number; payload: string }>(
      "SELECT seq, at, payload FROM events WHERE seq > ? ORDER BY seq LIMIT ?", seq, limit,
    ).map((row) => eventSchema.parse({ ...JSON.parse(row.payload), type: "event", seq: row.seq, at: row.at }));
  }

  registerAssistant(id: string): void {
    this.#db.prepare("INSERT INTO assistants (id) VALUES (?) ON CONFLICT DO NOTHING").run(id);
  }

  session(id: string): Session | undefined {
    return this.#get<Session>(`SELECT ${sessionColumns} FROM sessions WHERE id = ?`, id);
  }

  sessions(): Session[] {
    return this.#all<Session>(`SELECT ${sessionColumns} FROM sessions ORDER BY updated_at DESC, id`);
  }

  createSession(session: Session): void {
    this.#db.prepare("INSERT INTO sessions (id, assistant_id, created_at, updated_at, provider) VALUES (?, ?, ?, ?, ?)").run(
      session.id, session.assistantId, session.createdAt, session.updatedAt, session.provider ?? "deepseek",
    );
  }

  encryptedModelKey(): Uint8Array | undefined {
    return this.#get<{ ciphertext: Uint8Array }>("SELECT ciphertext FROM model_keys WHERE provider = 'deepseek'")?.ciphertext;
  }

  modelKeyStatus(): ModelKeyStatus | undefined {
    const row = this.#get<{ last4: string; setAt: number }>(
      "SELECT last_four AS last4, set_at AS setAt FROM model_keys WHERE provider = 'deepseek'",
    );
    return row && { isSet: true, ...row, lastVerification: "valid" };
  }

  saveModelKey(ciphertext: Uint8Array, last4: string, at: number): void {
    this.#db.prepare(`
      INSERT INTO model_keys (provider, ciphertext, last_four, set_at) VALUES ('deepseek', ?, ?, ?)
      ON CONFLICT(provider) DO UPDATE SET ciphertext = excluded.ciphertext,
        last_four = excluded.last_four, set_at = excluded.set_at
    `).run(ciphertext, last4, at);
  }

  removeModelKey(): boolean {
    return this.#db.prepare("DELETE FROM model_keys WHERE provider = 'deepseek'").run().changes === 1;
  }

  modelDefaults(): ModelDefault[] {
    const rows = this.#all<Required<ModelDefault>>(
      "SELECT assistant_scope AS assistantId, provider, model FROM model_defaults ORDER BY assistant_scope",
    );
    return rows.map(({ assistantId, provider, model }) => ({
      ...(assistantId ? { assistantId } : {}), provider, model,
    }));
  }

  saveModelDefault({ assistantId, provider, model }: ModelDefault): void {
    this.#db.prepare(`
      INSERT INTO model_defaults (assistant_scope, provider, model) VALUES (?, ?, ?)
      ON CONFLICT(assistant_scope) DO UPDATE SET provider = excluded.provider, model = excluded.model
    `).run(assistantId ?? "", provider, model);
  }

  createMessage(message: Message, seq: number, promptPrefix: string | null = null): void {
    this.#db.prepare(`
      INSERT INTO messages (id, session_id, created_seq, role, status, text, created_at, finished_at, reason, prompt_prefix)
      VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `).run(
      message.id, message.sessionId, seq, message.role, message.status, message.text,
      message.createdAt, message.finishedAt, message.reason, promptPrefix,
    );
    this.#touchSession(message.sessionId, message.createdAt);
  }

  #touchSession(id: string, at: number): void {
    this.#db.prepare("UPDATE sessions SET updated_at = MAX(updated_at, ?) WHERE id = ?").run(at, id);
  }

  activeMessage(sessionId: string): StoredMessage | undefined {
    return this.#get<StoredMessage>(
      `SELECT ${messageColumns} FROM messages WHERE session_id = ? AND status = 'generating'`, sessionId,
    );
  }

  generatingMessages(): StoredMessage[] {
    return this.#all<StoredMessage>(`SELECT ${messageColumns} FROM messages WHERE status = 'generating' ORDER BY created_seq`);
  }

  finishMessage(message: Message, status: "completed" | "stopped" | "failed", text: string, at: number, reason: string | null): void {
    const result = this.#db.prepare(`
      UPDATE messages SET status = ?, text = ?, finished_at = ?, reason = ? WHERE id = ? AND status = 'generating'
    `).run(status, text, at, reason, message.id);
    if (result.changes !== 1) throw new Error("A live reply was required.");
    this.#touchSession(message.sessionId, at);
  }

  messages(sessionId: string, beforeSeq: number | undefined, limit: number): StoredMessage[] {
    return this.#all<StoredMessage>(`
      SELECT ${messageColumns} FROM messages
      WHERE session_id = ? AND created_seq < ?
      ORDER BY created_seq DESC LIMIT ?
    `, sessionId, beforeSeq ?? Number.MAX_SAFE_INTEGER, limit);
  }

  modelHistory(sessionId: string): ModelMessage[] {
    const rows = this.#all<Message & { promptPrefix: string | null }>(`
      SELECT ${messageColumns}, prompt_prefix AS promptPrefix FROM messages
      WHERE session_id = ? AND status != 'generating' ORDER BY created_seq DESC LIMIT 129
    `, sessionId);
    const history: ModelMessage[] = [];
    let bytes = 0;
    for (const row of rows) {
      let content = row.text;
      if (row.role === "user") content = (row.promptPrefix ?? "") + content;
      if (row.role === "assistant" && row.status !== "completed") {
        content += row.text ? "\n[这条回复未完成]" : "[这次没有收到完整回复]";
      }
      bytes += Buffer.byteLength(content);
      if (bytes > 200_000) break;
      history.push({ role: row.role, content, timestamp: row.createdAt });
    }
    if (history.at(-1)?.role === "assistant") history.pop();
    return history.reverse();
  }

  recordUsage(messageId: string, purpose: "chat" | "memory", usage: TokenUsage): void {
    this.#db.prepare(`
      INSERT INTO model_usage (message_id, purpose, input_tokens, output_tokens,
        cache_read_tokens, cache_write_tokens, total_tokens)
      VALUES (?, ?, ?, ?, ?, ?, ?)
    `).run(messageId, purpose, usage.input, usage.output, usage.cacheRead, usage.cacheWrite, usage.total);
  }

  memories(): Memory[] {
    return this.#all<Memory>(`SELECT ${memoryColumns} FROM memories ORDER BY created_at, id`);
  }

  *confirmedMemories(assistantId: string): Iterable<string> {
    const rows = this.#db.prepare(`
      SELECT text FROM memories WHERE assistant_id = ? AND status = 'confirmed' ORDER BY confirmed_at, created_at, id
    `).iterate(assistantId);
    for (const row of rows) yield row.text as string;
  }

  memory(id: string): Memory | undefined {
    return this.#get<Memory>(`SELECT ${memoryColumns} FROM memories WHERE id = ?`, id);
  }

  memoryByText(assistantId: string, text: string): Memory | undefined {
    return this.#get<Memory>(`SELECT ${memoryColumns} FROM memories WHERE assistant_id = ? AND text = ?`, assistantId, text);
  }

  insertMemory(memory: Memory): void {
    this.#db.prepare("INSERT INTO memories VALUES (?, ?, ?, ?, ?, ?, ?, ?)").run(
      memory.id, memory.assistantId, memory.text, memory.status, memory.sourceMessageId, memory.createdAt,
      memory.updatedAt, memory.status === "confirmed" ? memory.updatedAt : null,
    );
  }

  confirmMemory(id: string, at: number, sourceMessageId: string | null = null): void {
    this.#db.prepare(`
      UPDATE memories SET status = 'confirmed', source_message_id = COALESCE(?, source_message_id),
        updated_at = ?, confirmed_at = ? WHERE id = ?
    `).run(sourceMessageId, at, at, id);
  }

  updateMemory(id: string, text: string, at: number): void {
    this.#db.prepare("UPDATE memories SET text = ?, updated_at = ? WHERE id = ?").run(text, at, id);
  }

  deleteMemory(id: string): void {
    this.#db.prepare("DELETE FROM memories WHERE id = ?").run(id);
  }

  savePairCode(hash: Uint8Array, now: number, expiresAt: number): void {
    this.#db.prepare("DELETE FROM pairing_codes WHERE expires_at <= ?").run(now);
    this.#db.prepare("INSERT INTO pairing_codes VALUES (?, ?, NULL)").run(hash, expiresAt);
  }

  validPairHashes(now: number): Uint8Array[] {
    return this.#all<{ code_hash: Uint8Array }>(
      "SELECT code_hash FROM pairing_codes WHERE used_at IS NULL AND expires_at > ?", now,
    ).map((row) => row.code_hash);
  }

  consumePairCode(hash: Uint8Array, now: number): void {
    this.#db.prepare("UPDATE pairing_codes SET used_at = ? WHERE code_hash = ?").run(now, hash);
  }

  insertDevice(id: string, name: string, tokenHash: Uint8Array, at: number): void {
    this.#db.prepare("INSERT INTO devices VALUES (?, ?, ?, ?, NULL)").run(id, name, tokenHash, at);
  }

  deviceTokenHash(id: string): Uint8Array | undefined {
    return this.#get<{ token_hash: Uint8Array }>(
      "SELECT token_hash FROM devices WHERE id = ? AND revoked_at IS NULL", id,
    )?.token_hash;
  }

  devices(): Device[] {
    return this.#all<Device>(`
      SELECT id, name, created_at AS createdAt, revoked_at AS revokedAt FROM devices ORDER BY created_at, id
    `);
  }

  revokeDevice(id: string, at: number): boolean {
    const row = this.#db.prepare("UPDATE devices SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?").run(at, id);
    return row.changes === 1;
  }
}
