import { chmodSync, lstatSync, unlinkSync } from "node:fs";
import { createServer, request } from "node:http";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { idSchema, nodeSchema } from "@clio/protocol";
import type { NodeState } from "@clio/protocol";
import type { Server } from "node:http";

type RevokeResult = "revoked" | "not_found" | "not_primary";
type AdminOperation = { kind: "revoke"; deviceId: string } | { kind: "promote" };

export function acquireServiceLock(directory: string): () => void {
  const lock = new DatabaseSync(join(directory, "runtime.sqlite"));
  try {
    // Use a separate SQLite file so this process lock leaves the data WAL writable.
    lock.exec("BEGIN IMMEDIATE");
  } catch {
    lock.close();
    throw new Error("Clio Brain already owns this data directory or is starting.");
  }
  return () => lock.close();
}

function pathIn(directory: string): string {
  return join(directory, "admin.sock");
}

export async function startAdmin(directory: string, control: {
  revokeDevice: (id: string) => RevokeResult;
  promote: () => NodeState;
}): Promise<Server | undefined> {
  if (process.platform === "win32") return undefined;
  const path = pathIn(directory);
  try {
    if (!lstatSync(path).isSocket()) throw new Error("Clio Brain admin socket path is occupied.");
    unlinkSync(path);
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
  }

  const server = createServer({ requestTimeout: 3_000, headersTimeout: 3_000 }, (req, res) => {
    function reply(status: number, body: unknown): void {
      res.writeHead(status, { "content-type": "application/json", connection: "close" });
      res.end(JSON.stringify(body));
    }
    if (req.method !== "POST") return reply(405, { error: "method_not_allowed" });
    try {
      if (req.url === "/node/promote") return reply(200, control.promote());
      const id = idSchema.safeParse(/^\/devices\/([^/]+)\/revoke$/.exec(req.url ?? "")?.[1]);
      if (!id.success) return reply(404, { error: "not_found" });
      return reply(200, { status: control.revokeDevice(id.data) });
    } catch {
      return reply(503, { error: "temporary_failure" });
    }
  });
  await new Promise<void>((resolve, reject) => {
    server.once("error", reject);
    server.listen(path, () => {
      server.off("error", reject);
      resolve();
    });
  });
  try {
    chmodSync(path, 0o600);
  } catch (error) {
    server.close();
    throw error;
  }
  return server;
}

export async function callAdmin(directory: string, operation: AdminOperation): Promise<NodeState | RevokeResult | undefined> {
  if (process.platform === "win32") return undefined;
  const path = operation.kind === "promote" ? "/node/promote" : `/devices/${operation.deviceId}/revoke`;
  return new Promise((resolve, reject) => {
    const req = request({ socketPath: pathIn(directory), path, method: "POST", timeout: 3_000 }, (res) => {
      res.setEncoding("utf8");
      let body = "";
      res.on("data", (chunk: string) => { body += chunk; });
      res.on("error", reject);
      res.on("end", () => {
        try {
          if (res.statusCode !== 200) throw new Error("The running Clio Brain could not apply the command.");
          const value: unknown = JSON.parse(body);
          if (operation.kind === "promote") return resolve(nodeSchema.parse(value));
          const { status } = value as { status: unknown };
          if (status !== "revoked" && status !== "not_found" && status !== "not_primary") {
            throw new Error("Unexpected Clio Brain admin response.");
          }
          resolve(status);
        } catch (error) {
          reject(error);
        }
      });
    });
    req.on("timeout", () => req.destroy(new Error("The running Clio Brain did not respond.")));
    req.on("error", (error: NodeJS.ErrnoException) => {
      if (error.code === "ENOENT" || error.code === "ECONNREFUSED") resolve(undefined);
      else reject(error);
    });
    req.end();
  });
}
