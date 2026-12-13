export interface ModelMessage {
  role: "user" | "assistant";
  content: string;
  timestamp: number;
}

export interface TokenUsage {
  input: number;
  output: number;
  cacheRead: number;
  cacheWrite: number;
  total: number;
}

export interface ModelRequest {
  purpose: "chat" | "memory";
  model?: string;
  systemPrompt: string;
  messages: readonly ModelMessage[];
  signal: AbortSignal;
}

export type ModelResult =
  | { status: "completed"; usage?: TokenUsage }
  | { status: "failed"; reason: "unavailable" | "incomplete" | "missing_key" | "signed_out"; usage?: TokenUsage };

export interface ModelProvider {
  stream(request: ModelRequest, onText: (text: string) => void): Promise<ModelResult>;
}
