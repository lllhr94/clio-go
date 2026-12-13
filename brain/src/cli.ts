#!/usr/bin/env node
import { join } from "node:path";
import type { Server } from "node:http";
import { ProxyAgent, setGlobalDispatcher } from "undici";
import { idSchema } from "@clio/protocol";
import { acquireServiceLock, callAdmin, startAdmin } from "./admin.ts";
import { loadAssistants } from "./assistants.ts";
import { DeviceAuth } from "./auth.ts";
import { dataDirectory, listenOptions } from "./config.ts";
import { ModelSettings } from "./models.ts";
import { createBrainServer } from "./server.ts";
import { BrainStore } from "./storage/store.ts";

const usage = "Usage: clio-brain serve | pair | device list | device revoke <id> | node show | node promote";

function print(value: unknown): void {
  console.log(JSON.stringify(value, null, 2));
}

async function serve(directory: string): Promise<void> {
  const { host, port, timeZone } = listenOptions();
  const chatGptProxy = process.env.CLIO_CHATGPT_PROXY?.trim() || undefined;
  if (chatGptProxy && !/^http:\/\/127\.0\.0\.1:\d{1,5}$/.test(chatGptProxy)) {
    throw new Error("CLIO_CHATGPT_PROXY must look like http://127.0.0.1:<port>.");
  }
  // pi-ai's ChatGPT sign-in uses the global fetch. DeepSeek and the chat
  // requests carry their own agents, so only the sign-in goes through here.
  if (chatGptProxy) setGlobalDispatcher(new ProxyAgent(chatGptProxy));
  const unlock = acquireServiceLock(directory);
  let store: BrainStore | undefined;
  let server: ReturnType<typeof createBrainServer> | undefined;
  let admin: Server | undefined;

  let closing = false;
  async function shutdown(): Promise<void> {
    if (closing) return;
    closing = true;
    try {
      await server?.close();
      if (admin) {
        const local = admin;
        await new Promise<void>((resolve) => {
          local.close(() => resolve());
          local.closeAllConnections();
        });
      }
    } finally {
      store?.close();
      unlock();
    }
  }

  function fatal(): void {
    console.error("Clio Brain stopped after a background storage error.");
    process.exitCode = 1;
    void shutdown().catch(() => { process.exitCode = 1; });
  }

  try {
    store = new BrainStore(join(directory, "brain.sqlite"));
    const assistants = loadAssistants(directory);
    const models = new ModelSettings({
      store,
      keyFile: join(directory, "model-keyring.key"),
      codexLoginFile: join(directory, "chatgpt-login.enc"),
      legacyKey: process.env.DEEPSEEK_API_KEY,
      codexProxy: chatGptProxy,
    });
    server = createBrainServer({ store, assistants, models, timeZone, fatal });
    const http = server.http;
    await new Promise<void>((resolve, reject) => {
      http.once("error", reject);
      http.listen(port, host, () => {
        http.off("error", reject);
        resolve();
      });
    });
    admin = await startAdmin(directory, server);
    process.once("SIGINT", () => { void shutdown().catch(fatal); });
    process.once("SIGTERM", () => { void shutdown().catch(fatal); });
    console.log("Clio Brain is listening.");
  } catch {
    await shutdown();
    throw new Error("Clio Brain could not start. Check the data directory, bind address and port.");
  }
}

async function main(args: string[]): Promise<void> {
  const [command, subcommand, id] = args;
  if (args.length === 1 && (command === "--help" || command === "-h")) {
    console.log(usage);
    return;
  }
  if (command === "serve" && args.length === 1) {
    await serve(dataDirectory());
    return;
  }
  const pair = command === "pair" && args.length === 1;
  const list = command === "device" && subcommand === "list" && args.length === 2;
  const show = command === "node" && subcommand === "show" && args.length === 2;
  const promote = command === "node" && subcommand === "promote" && args.length === 2;
  const revoke = command === "device" && subcommand === "revoke" && args.length === 3 && idSchema.safeParse(id).success;
  if (!pair && !list && !show && !promote && !revoke) throw new Error(usage);

  const directory = dataDirectory();
  let unlock: (() => void) | undefined;
  if (promote || revoke) {
    const command = promote ? { kind: "promote" as const } : { kind: "revoke" as const, deviceId: id! };
    const result = await callAdmin(directory, command);
    if (result !== undefined) {
      if (typeof result === "string" && result !== "revoked") throw new Error(result);
      print(result);
      return;
    }
    unlock = acquireServiceLock(directory);
  }

  let store: BrainStore | undefined;
  try {
    store = new BrainStore(join(directory, "brain.sqlite"));
    const auth = new DeviceAuth(store);
    if (pair) {
      const code = auth.issueCode();
      if (!code) throw new Error("The node must be primary to issue a pairing code.");
      console.log(code);
    } else if (list) {
      print(store.devices());
    } else if (show) {
      print(store.node());
    } else if (promote) {
      print(store.transaction(() => store!.promote()));
    } else {
      const result = auth.revoke(id!);
      if (result !== "revoked") throw new Error(result);
      print(result);
    }
  } finally {
    store?.close();
    unlock?.();
  }
}

if (process.platform !== "win32") process.umask(0o077);
main(process.argv.slice(2)).catch((error: unknown) => {
  const message = error instanceof Error && !("code" in error) ? error.message : "Clio Brain could not complete the command.";
  console.error(message);
  process.exitCode = 1;
});
