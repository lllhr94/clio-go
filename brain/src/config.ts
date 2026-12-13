import { mkdirSync, statSync } from "node:fs";
import { isIP } from "node:net";
import { networkInterfaces } from "node:os";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export function dataDirectory(): string {
  const localData = fileURLToPath(new URL("../../data", import.meta.url));
  const directory = resolve(process.env.CLIO_BRAIN_DATA_DIR || localData);
  mkdirSync(directory, { recursive: true, mode: 0o700 });
  if (process.platform !== "win32" && (statSync(directory).mode & 0o077) !== 0) {
    throw new Error("The Clio Brain data directory must be private (mode 0700).");
  }
  return directory;
}

export function listenOptions(): { host: string; port: number; timeZone: string } {
  const host = process.env.CLIO_BRAIN_HOST?.trim() || "127.0.0.1";
  const ipVersion = isIP(host);
  const loopback = (ipVersion === 4 && host.startsWith("127.")) || host === "::1";
  const tailnet = !!ipVersion && networkInterfaces().tailscale0?.some(({ address }) => address === host);
  if (!loopback && !tailnet) throw new Error("Use a loopback address or an address assigned to tailscale0.");
  const rawPort = process.env.CLIO_BRAIN_PORT ?? "7420";
  const port = Number(rawPort);
  if (!/^\d+$/.test(rawPort) || !Number.isInteger(port) || port < 1 || port > 65_535) {
    throw new Error("Invalid Clio Brain port.");
  }
  const timeZone = process.env.CLIO_BRAIN_TIME_ZONE ?? Intl.DateTimeFormat().resolvedOptions().timeZone;
  try {
    new Intl.DateTimeFormat("zh-CN", { timeZone });
  } catch {
    throw new Error("Invalid Clio Brain IANA time zone.");
  }
  return { host, port, timeZone };
}
