import { createServer } from "node:http";
import { getRequestListener } from "@hono/node-server";
import { Hono } from "hono";
import { bodyLimit } from "hono/body-limit";
import { WebSocket, WebSocketServer } from "ws";
import type { RawData } from "ws";
import { clientMessageSchema, pairRequestSchema } from "@clio/protocol";
import type { ClientMessage, ServerMessage } from "@clio/protocol";
import { DeviceAuth, PairRateLimit } from "./auth.ts";
import { Brain } from "./brain.ts";
import type { AssistantProfile } from "./assistants.ts";
import type { ModelSettings } from "./models.ts";
import type { BrainStore } from "./storage/store.ts";

const MAX_PENDING_BYTES = 2 * 1024 * 1024;

interface Peer {
  socket: WebSocket;
  deviceId: string;
  phase: "hello" | "replay" | "ready";
  helloTimer: NodeJS.Timeout;
  alive: boolean;
}

interface ServerOptions {
  store: BrainStore;
  models: ModelSettings;
  assistants: ReadonlyMap<string, AssistantProfile>;
  timeZone: string;
  now?: () => number;
  fatal: () => void;
}

function jsonFrame(data: RawData): unknown {
  const bytes = Buffer.isBuffer(data) ? data : Array.isArray(data) ? Buffer.concat(data) : Buffer.from(data);
  const text = bytes.toString("utf8");
  return JSON.parse(text);
}

function send(peer: Peer, message: ServerMessage): void {
  if (peer.socket.readyState !== WebSocket.OPEN) return;
  if (peer.socket.bufferedAmount > MAX_PENDING_BYTES) {
    peer.socket.terminate();
    return;
  }
  peer.socket.send(JSON.stringify(message), (error) => {
    if (error) peer.socket.terminate();
  });
}

export function createBrainServer(options: ServerOptions) {
  const store = options.store;
  const peers = new Set<Peer>();
  const auth = new DeviceAuth(store, options.now);
  const brain = new Brain({
    ...options,
    publish(message, deviceId) {
      for (const peer of peers) {
        if (peer.phase === "ready" && (deviceId === undefined || peer.deviceId === deviceId)) send(peer, message);
      }
    },
  });

  const limit = new PairRateLimit(options.now);
  const app = new Hono<{ Bindings: { incoming: { socket: { remoteAddress?: string } } } }>();
  app.onError((_error, c) => c.json({ error: "temporary_failure" }, 503));

  const source = (bindings: { incoming: { socket: { remoteAddress?: string } } }) =>
    bindings.incoming.socket.remoteAddress ?? "unknown";
  app.post("/pair", async (c, next) => {
    c.header("Cache-Control", "no-store");
    const ip = source(c.env);
    if (limit.isBlocked(ip)) return c.json({ error: "rate_limited" }, 429);
    return next();
  }, bodyLimit({
    maxSize: 2_048,
    onError: (c) => {
      limit.fail(source(c.env));
      return c.json({ error: "invalid_request" }, 413);
    },
  }), async (c) => {
    const ip = source(c.env);
    let request: unknown;
    try {
      request = await c.req.json();
    } catch {
      request = null;
    }
    if (limit.isBlocked(ip)) return c.json({ error: "rate_limited" }, 429);
    const parsed = pairRequestSchema.safeParse(request);
    if (!parsed.success) {
      limit.fail(ip);
      return c.json({ error: "invalid_request" }, 400);
    }
    const result = auth.pair(parsed.data.code, parsed.data.deviceName);
    if (result.status === "paired") return c.json(result.response);
    if (result.status === "not_primary") return c.json({ error: result.status }, 409);
    limit.fail(ip);
    return c.json({ error: result.status }, 401);
  });
  app.get("/ws", (c) => c.text("WebSocket upgrade required", 426));

  const http = createServer({
    requestTimeout: 15_000,
    headersTimeout: 10_000,
    connectionsCheckingInterval: 1_000,
  }, getRequestListener(app.fetch, { overrideGlobalObjects: false }));

  const wss = new WebSocketServer({ noServer: true, perMessageDeflate: false, maxPayload: 64 * 1024 });
  http.on("upgrade", (request, socket, head) => {
    const onSocketError = () => socket.destroy();
    socket.on("error", onSocketError);
    function reject(status: string): void {
      socket.end(`HTTP/1.1 ${status}\r\nConnection: close\r\nContent-Length: 0\r\n\r\n`);
    }
    if (request.url !== "/ws") return reject("404 Not Found");
    if (request.headers.origin !== undefined) return reject("403 Forbidden");
    let deviceId: string | undefined;
    try {
      deviceId = auth.authenticate(request.headers.authorization);
    } catch {
      return reject("503 Service Unavailable");
    }
    if (!deviceId) return reject("401 Unauthorized");
    const authenticated = deviceId;
    socket.removeListener("error", onSocketError);
    wss.handleUpgrade(request, socket, head, (ws) => connect(ws, authenticated));
  });

  const heartbeat = setInterval(() => {
    for (const peer of peers) {
      if (!peer.alive) {
        peer.socket.terminate();
      } else if (peer.socket.readyState === WebSocket.OPEN) {
        peer.alive = false;
        peer.socket.ping();
      }
    }
  }, 30_000);
  heartbeat.unref();

  function connect(socket: WebSocket, deviceId: string): void {
    const peer: Peer = {
      socket, deviceId, phase: "hello", alive: true,
      helloTimer: setTimeout(() => socket.close(1008, "Hello required"), 10_000),
    };
    peer.helloTimer.unref();
    peers.add(peer);
    socket.on("pong", () => { peer.alive = true; });
    socket.on("error", () => socket.terminate());
    socket.on("close", () => {
      clearTimeout(peer.helloTimer);
      peers.delete(peer);
    });
    socket.on("message", (data, binary) => {
      if (socket.readyState !== WebSocket.OPEN) return;
      let value: unknown;
      try {
        value = binary ? null : jsonFrame(data);
      } catch {
        value = null;
      }
      const parsed = clientMessageSchema.safeParse(value);
      if (!parsed.success) return send(peer, { type: "error", code: "invalid_message" });
      try {
        receive(peer, parsed.data);
      } catch {
        send(peer, { type: "error", code: "temporary_failure" });
      }
    });
  }

  async function replay(peer: Peer, lastSeq: number): Promise<void> {
    const first = store.latestSeq();
    send(peer, { type: "welcome", ...store.node(), seq: first });
    if (lastSeq > first) {
      send(peer, { type: "error", code: "cursor_ahead" });
      peer.socket.close(1008, "Invalid cursor");
      return;
    }
    let cursor = lastSeq;
    while (peer.socket.readyState === WebSocket.OPEN) {
      const events = store.eventsAfter(cursor, 16);
      if (!events.length) {
        // This handoff is synchronous. Live publications can only follow these frames.
        for (const snapshot of brain.snapshots()) send(peer, snapshot);
        send(peer, { type: "ready", seq: cursor });
        peer.phase = "ready";
        const challenge = options.models.codex.pendingLogin(peer.deviceId);
        if (challenge) send(peer, challenge);
        return;
      }
      for (const event of events) {
        if (peer.socket.readyState !== WebSocket.OPEN) return;
        await new Promise<void>((resolve, reject) => {
          peer.socket.send(JSON.stringify(event), (error) => error ? reject(error) : resolve());
        });
        cursor = event.seq;
      }
    }
  }

  function receive(peer: Peer, input: ClientMessage): void {
    if (input.type === "hello") {
      if (peer.phase !== "hello") return send(peer, { type: "error", code: "already_initialized" });
      clearTimeout(peer.helloTimer);
      peer.phase = "replay";
      void replay(peer, input.lastSeq ?? 0).catch(() => peer.socket.terminate());
      return;
    }
    if (peer.phase !== "ready") {
      return send(peer, { type: "error", code: peer.phase === "hello" ? "hello_required" : "replay_in_progress" });
    }
    switch (input.type) {
      case "sessions.list":
        return send(peer, { type: "sessions.list", sessions: store.sessions() });
      case "messages.list": {
        if (!store.session(input.sessionId)) return send(peer, { type: "error", code: "session_not_found" });
        const page = store.messages(input.sessionId, input.beforeSeq, input.limit + 1);
        const messages = page.slice(0, input.limit).reverse();
        const nextBeforeSeq = page.length > input.limit ? messages[0]?.seq : undefined;
        return send(peer, { type: "messages.list", sessionId: input.sessionId, messages, nextBeforeSeq });
      }
      case "memory.list":
        return send(peer, { type: "memory.list", memories: store.memories() });
      case "models.list":
        void options.models.list().then((models) => send(peer, models)).catch(() => {
          send(peer, { type: "error", code: "temporary_failure" });
        });
        return;
      default:
        void brain.command(input, peer.deviceId, (receipt) => send(peer, receipt)).catch(() => {
          send(peer, { type: "error", code: "temporary_failure" });
        });
    }
  }

  return {
    http,
    revokeDevice(deviceId: string) {
      const result = auth.revoke(deviceId);
      if (result === "revoked") {
        for (const peer of peers) {
          if (peer.deviceId === deviceId) peer.socket.terminate();
        }
        options.models.codex.revoke(deviceId);
      }
      return result;
    },
    promote() {
      const node = brain.promote();
      for (const peer of peers) peer.socket.close(4001, "Epoch changed");
      return node;
    },
    async close() {
      clearInterval(heartbeat);
      const shutdown = brain.shutdown();
      for (const peer of peers) {
        clearTimeout(peer.helloTimer);
        peer.socket.terminate();
      }
      wss.close();
      if (http.listening) {
        await new Promise<void>((resolve) => {
          http.close(() => resolve());
          http.closeAllConnections();
        });
      }
      await shutdown;
    },
  };
}
