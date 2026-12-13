import { describe, expect, it } from "vitest";
import { DeepSeekProvider } from "./deepseek.ts";
import type { ModelRequest } from "./provider.ts";

const request: ModelRequest = {
  purpose: "chat",
  systemPrompt: "固定前缀",
  messages: [
    { role: "user", content: "[时间] 之前的话", timestamp: 1 },
    { role: "assistant", content: "上次的回复", timestamp: 2 },
    { role: "user", content: "[时间] 现在的话", timestamp: 3 },
  ],
  signal: new AbortController().signal,
};

function reply(): Response {
  const chunk = {
    id: "fake-reply",
    created: 1,
    model: "deepseek-flash",
    object: "chat.completion.chunk",
  };
  const payloads = [
    { ...chunk, choices: [{ index: 0, delta: { role: "assistant", content: "你" }, finish_reason: null }] },
    { ...chunk, choices: [{ index: 0, delta: { content: "好" }, finish_reason: null }] },
    { ...chunk, choices: [{ index: 0, delta: {}, finish_reason: "stop" }] },
    { ...chunk, choices: [], usage: { prompt_tokens: 25, completion_tokens: 3, total_tokens: 28, prompt_cache_hit_tokens: 10 } },
  ];
  const sse = payloads.map((payload) => `data: ${JSON.stringify(payload)}\n\n`).join("") + "data: [DONE]\n\n";
  return new Response(sse, { headers: { "content-type": "text/event-stream" } });
}

describe("pinned DeepSeek wire contract", () => {
  it("streams chat and usage with a fixed HTTPS origin, no tools and no redirects", async () => {
    let sent: Record<string, unknown> | undefined;
    let endpoint = "";
    let redirect: RequestRedirect | undefined;
    let authorization: string | null = null;
    let directDispatcher = false;
    const provider = new DeepSeekProvider("test-key", async (input, init) => {
      endpoint = String(input);
      sent = JSON.parse(String(init?.body));
      redirect = init?.redirect;
      authorization = new Headers(init?.headers).get("authorization");
      directDispatcher = !!init && "dispatcher" in init;
      return reply();
    });
    const deltas: string[] = [];
    const result = await provider.stream(request, (delta) => deltas.push(delta));
    expect(result).toEqual({
      status: "completed", usage: { input: 15, output: 3, cacheRead: 10, cacheWrite: 0, total: 28 },
    });
    expect(deltas).toEqual(["你", "好"]);
    expect(endpoint).toBe("https://api.deepseek.com/chat/completions");
    expect(authorization).toBe("Bearer test-key");
    expect(redirect).toBe("error");
    expect(directDispatcher).toBe(true);
    expect(sent).toMatchObject({
      model: "deepseek-flash",
      stream: true,
      thinking: { type: "disabled" },
      messages: [
        { role: "system", content: "固定前缀" },
        { role: "user", content: "[时间] 之前的话" },
        { role: "assistant", content: "上次的回复" },
        { role: "user", content: "[时间] 现在的话" },
      ],
    });
    expect(sent).not.toHaveProperty("tools");
    expect(sent).not.toHaveProperty("tool_choice");
    expect(sent).not.toHaveProperty("response_format");
  });

  it("requests a bounded JSON response for memory extraction", async () => {
    let sent: Record<string, unknown> | undefined;
    const provider = new DeepSeekProvider("test-key", async (_input, init) => {
      sent = JSON.parse(String(init?.body));
      return reply();
    });
    await provider.stream({ ...request, purpose: "memory" }, () => {});
    expect(sent).toMatchObject({ response_format: { type: "json_object" }, max_tokens: 512 });
    expect(sent).not.toHaveProperty("tools");
  });

  it("passes cancellation through to the transport and skips dispatch without a key", async () => {
    let calls = 0;
    let transportAborted = false;
    const controller = new AbortController();
    const transport: typeof fetch = (_input, init) => {
      calls++;
      controller.abort();
      transportAborted = init?.signal?.aborted === true;
      return Promise.reject(new Error("test transport stopped"));
    };
    const missing = new DeepSeekProvider(undefined, transport);
    expect(await missing.stream(request, () => {})).toEqual({ status: "failed", reason: "missing_key" });
    expect(calls).toBe(0);
    const provider = new DeepSeekProvider("test-key", transport);
    const result = await provider.stream({ ...request, signal: controller.signal }, () => {});
    expect(result.status).toBe("failed");
    expect(calls).toBe(1);
    expect(transportAborted).toBe(true);
  });
});
