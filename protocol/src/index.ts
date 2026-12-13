import * as z from "zod";

export const idSchema = z.string().regex(/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$/);
const seq = z.int().min(0);
const eventSeq = seq.min(1);
const timestamp = z.int().min(0);
const wellFormed = /^[^\uD800-\uDFFF]*$/u;
const text = z.string().min(1).max(8_000).regex(/\S/).regex(wellFormed);
export const roleSchema = z.enum(["primary", "standby"]);
export const memoryStatusSchema = z.enum(["proposed", "confirmed"]);
export const modelProviderSchema = z.enum(["deepseek", "codex"]);
const modelId = z.string().regex(/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$/);
const modelDefaultSchema = z.strictObject({
  assistantId: idSchema.optional(),
  provider: modelProviderSchema,
  model: modelId,
});
const modelKeyStatusSchema = z.strictObject({
  isSet: z.boolean(),
  last4: z.string().regex(/^[a-zA-Z0-9_-]{4}$/).nullable(),
  setAt: timestamp.nullable(),
  lastVerification: z.literal("valid").nullable(),
});
const quotaWindow = z.strictObject({
  usedPercent: z.int().min(0).max(100),
  resetsAt: timestamp.nullable(),
});
const codexStatusSchema = z.strictObject({
  login: z.enum(["signed_in", "signed_out", "unavailable"]),
  rateLimits: z.strictObject({ fiveHour: quotaWindow.optional(), weekly: quotaWindow.optional() }).optional(),
});
const codexLoginFields = { type: z.literal("models.codex.login"), loginId: idSchema };
const codexLoginSchema = z.discriminatedUnion("status", [
  z.strictObject({
    ...codexLoginFields, status: z.literal("pending"),
    verificationUrl: z.literal("https://auth.openai.com/codex/device"),
    userCode: z.string().regex(/^[A-Z0-9]{3,10}(?:-[A-Z0-9]{3,10})?$/),
  }),
  z.strictObject({ ...codexLoginFields, status: z.enum(["succeeded", "cancelled"]) }),
  z.strictObject({
    ...codexLoginFields, status: z.literal("failed"),
    reason: z.enum(["codex_login_failed", "codex_unavailable"]),
  }),
]);

export const nodeSchema = z.strictObject({
  nodeId: idSchema,
  epoch: seq,
  role: roleSchema,
});

export const pairRequestSchema = z.strictObject({
  code: z.string().regex(/^[a-zA-Z0-9_-]{22}$/),
  deviceName: z.string().min(1).max(80).regex(/\S/).regex(wellFormed),
});

export const pairResponseSchema = nodeSchema.omit({ role: true }).extend({
  deviceId: idSchema,
  deviceToken: z.string().min(1),
});

export const pairErrorSchema = z.strictObject({
  error: z.enum(["invalid_request", "invalid_code", "rate_limited", "not_primary", "temporary_failure"]),
});

const sessionSchema = z.strictObject({
  id: idSchema,
  assistantId: idSchema,
  provider: modelProviderSchema.optional(),
  createdAt: timestamp,
  updatedAt: timestamp,
});

const messageSchema = z.strictObject({
  id: idSchema,
  sessionId: idSchema,
  role: z.enum(["user", "assistant"]),
  status: z.enum(["generating", "completed", "failed", "stopped"]),
  text: z.string(),
  createdAt: timestamp,
  finishedAt: timestamp.nullable(),
  reason: z.string().nullable(),
});

const memorySchema = z.strictObject({
  id: idSchema,
  assistantId: idSchema,
  text,
  status: memoryStatusSchema,
  sourceMessageId: idSchema,
  createdAt: timestamp,
  updatedAt: timestamp,
});

export const commandSchema = z.discriminatedUnion("type", [
  z.strictObject({
    type: z.literal("send"),
    id: idSchema,
    sessionId: idSchema.optional(),
    assistantId: idSchema.optional(),
    provider: modelProviderSchema.optional(),
    text,
  }),
  z.strictObject({ type: z.literal("stop"), id: idSchema, sessionId: idSchema }),
  z.strictObject({ type: z.literal("memory.confirm"), id: idSchema, memoryId: idSchema }),
  z.strictObject({ type: z.literal("memory.update"), id: idSchema, memoryId: idSchema, text }),
  z.strictObject({ type: z.literal("memory.delete"), id: idSchema, memoryId: idSchema }),
  z.strictObject({
    type: z.literal("models.setKey"), id: idSchema, provider: modelProviderSchema,
    apiKey: z.string().min(1).max(512),
  }),
  z.strictObject({ type: z.literal("models.removeKey"), id: idSchema, provider: modelProviderSchema }),
  modelDefaultSchema.extend({ type: z.literal("models.setDefault"), id: idSchema }),
  z.strictObject({ type: z.literal("models.codex.login.start"), id: idSchema }),
  z.strictObject({ type: z.literal("models.codex.login.cancel"), id: idSchema }),
  z.strictObject({ type: z.literal("models.codex.logout"), id: idSchema }),
]);

export const clientMessageSchema = z.discriminatedUnion("type", [
  z.strictObject({ type: z.literal("hello"), lastSeq: seq.optional() }),
  z.strictObject({ type: z.literal("sessions.list") }),
  z.strictObject({
    type: z.literal("messages.list"),
    sessionId: idSchema,
    beforeSeq: eventSeq.optional(),
    limit: z.int().min(1).max(100),
  }),
  z.strictObject({ type: z.literal("memory.list") }),
  z.strictObject({ type: z.literal("models.list") }),
  commandSchema,
]);

const eventFields = { type: z.literal("event"), seq: eventSeq, at: timestamp };
const messageRef = { sessionId: idSchema, messageId: idSchema };
const memoryRef = { memoryId: idSchema, assistantId: idSchema, status: memoryStatusSchema };

export const eventSchema = z.discriminatedUnion("kind", [
  z.strictObject({ ...eventFields, kind: z.literal("session.created"), session: sessionSchema }),
  z.strictObject({ ...eventFields, kind: z.literal("message.created"), message: messageSchema }),
  z.strictObject({ ...eventFields, kind: z.literal("message.completed"), ...messageRef, text: z.string() }),
  z.strictObject({
    ...eventFields, kind: z.literal("message.failed"), ...messageRef, text: z.string(), reason: z.string(),
  }),
  z.strictObject({ ...eventFields, kind: z.literal("turn.stopped"), ...messageRef, text: z.string() }),
  z.strictObject({
    ...eventFields, kind: z.literal("memory.proposed"), ...memoryRef, status: z.literal("proposed"),
  }),
  z.strictObject({
    ...eventFields, kind: z.literal("memory.changed"), ...memoryRef,
    action: z.enum(["created", "confirmed", "updated", "deleted"]),
  }),
  z.strictObject({
    ...eventFields, kind: z.literal("models.key.changed"), provider: z.literal("deepseek"),
    key: modelKeyStatusSchema,
  }),
  z.strictObject({ ...eventFields, kind: z.literal("models.default.changed"), selection: modelDefaultSchema }),
]);

export const receiptSchema = z.strictObject({
  type: z.literal("receipt"),
  id: idSchema,
  status: z.enum(["accepted", "duplicate", "rejected"]),
  reason: z.enum([
    "not_primary", "id_conflict", "assistant_not_found", "assistant_mismatch", "session_not_found",
    "session_busy", "no_active_turn", "memory_not_found", "memory_conflict",
    "provider_mismatch", "provider_unavailable", "model_not_found", "device_revoked",
    "key_not_supported", "invalid_api_key", "key_rejected", "key_verification_rate_limited", "key_verification_unavailable",
    "codex_unavailable", "codex_login_in_progress", "codex_login_not_found", "codex_login_failed",
  ]).optional(),
  sessionId: idSchema.optional(),
  messageId: idSchema.optional(),
  seq: eventSeq.optional(),
});

export const serverMessageSchema = z.discriminatedUnion("type", [
  nodeSchema.extend({ type: z.literal("welcome"), seq }),
  z.strictObject({ type: z.literal("ready"), seq }),
  receiptSchema,
  eventSchema,
  z.strictObject({ type: z.literal("snapshot"), messageId: idSchema, text: z.string() }),
  z.strictObject({ type: z.literal("delta"), messageId: idSchema, offset: seq, text: z.string() }),
  z.strictObject({ type: z.literal("sessions.list"), sessions: z.array(sessionSchema) }),
  z.strictObject({
    type: z.literal("messages.list"),
    sessionId: idSchema,
    messages: z.array(messageSchema.extend({ seq: eventSeq })),
    nextBeforeSeq: eventSeq.optional(),
  }),
  z.strictObject({ type: z.literal("memory.list"), memories: z.array(memorySchema) }),
  z.strictObject({
    type: z.literal("models.list"),
    defaults: z.array(modelDefaultSchema),
    providers: z.array(z.discriminatedUnion("provider", [
      z.strictObject({
        provider: z.literal("deepseek"), chatAvailable: z.literal(true), models: z.array(modelId), key: modelKeyStatusSchema,
      }),
      codexStatusSchema.extend({
        provider: z.literal("codex"), chatAvailable: z.literal(true), models: z.array(modelId),
      }),
    ])),
  }),
  codexLoginSchema,
  z.strictObject({
    type: z.literal("error"),
    code: z.enum([
      "invalid_message", "hello_required", "replay_in_progress", "already_initialized",
      "cursor_ahead", "session_not_found", "temporary_failure",
    ]),
  }),
]);

export type NodeState = z.infer<typeof nodeSchema>;
export type Command = z.infer<typeof commandSchema>;
export type ClientMessage = z.infer<typeof clientMessageSchema>;
export type ServerMessage = z.infer<typeof serverMessageSchema>;
export type Receipt = z.infer<typeof receiptSchema>;
export type BrainEvent = z.infer<typeof eventSchema>;
export type Session = z.infer<typeof sessionSchema>;
export type Message = z.infer<typeof messageSchema>;
export type Memory = z.infer<typeof memorySchema>;
export type PairResponse = z.infer<typeof pairResponseSchema>;
export type ModelProviderId = z.infer<typeof modelProviderSchema>;
export type ModelDefault = z.infer<typeof modelDefaultSchema>;
export type ModelKeyStatus = z.infer<typeof modelKeyStatusSchema>;
export type CodexStatus = z.infer<typeof codexStatusSchema>;
export type CodexLogin = z.infer<typeof codexLoginSchema>;
