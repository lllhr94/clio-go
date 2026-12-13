import { execFile, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { expect, it } from "vitest";
import type { PairResponse } from "@clio/protocol";
import { Client, rejectedUpgrade } from "./fixtures.ts";

it.skipIf(process.platform === "win32")("controls the running CLI over its private admin socket", async () => {
  const directory = mkdtempSync(join(tmpdir(), "clio-admin-"));
  const reservation = createServer();
  reservation.listen(0, "127.0.0.1");
  await once(reservation, "listening");
  const { port } = reservation.address() as AddressInfo;
  await new Promise<void>((resolve) => reservation.close(() => resolve()));

  const cli = fileURLToPath(new URL("../src/cli.ts", import.meta.url));
  const env = {
    ...process.env,
    CLIO_BRAIN_DATA_DIR: directory,
    CLIO_BRAIN_HOST: "127.0.0.1",
    CLIO_BRAIN_PORT: String(port),
    DEEPSEEK_API_KEY: "",
  };
  const run = async (...args: string[]) => {
    const result = await promisify(execFile)(process.execPath, [cli, ...args], { env });
    return result.stdout.trim();
  };
  const service = spawn(process.execPath, [cli, "serve"], { env, stdio: ["ignore", "pipe", "pipe"] });
  let stdout = "";
  let stderr = "";
  service.stdout.on("data", (data) => { stdout += data.toString(); });
  service.stderr.on("data", (data) => { stderr += data.toString(); });
  const exited = once(service, "exit");
  try {
    await expect.poll(() => service.exitCode ?? stdout.trim(), { timeout: 6_000 }).toBe("Clio Brain is listening.");
    expect(JSON.parse(await run("node", "show"))).toMatchObject({ role: "standby", epoch: 0 });
    expect(JSON.parse(await run("node", "promote"))).toMatchObject({ role: "primary", epoch: 1 });
    await expect(run("serve")).rejects.toThrow("already owns this data directory");

    const code = await run("pair");
    const pair = await fetch(`http://127.0.0.1:${port}/pair`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ code, deviceName: "CLI Test" }),
    });
    expect(pair.status).toBe(200);
    const device = await pair.json() as PairResponse;
    const endpoint = `ws://127.0.0.1:${port}/ws`;
    const client = await Client.connect(endpoint, device.deviceToken);
    await client.hello();

    const close = once(client.socket, "close");
    expect(JSON.parse(await run("device", "revoke", device.deviceId))).toBe("revoked");
    await close;
    expect(await rejectedUpgrade(endpoint, `Bearer ${device.deviceToken}`)).toBe(401);
    expect(stderr).toBe("");
    expect(stdout).not.toContain(code);
    expect(stdout).not.toContain(device.deviceToken);
  } finally {
    service.kill("SIGTERM");
    await exited;
    rmSync(directory, { recursive: true, force: true });
  }
}, 12_000);
