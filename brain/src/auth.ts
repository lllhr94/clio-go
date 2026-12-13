import { createHash, randomBytes, randomUUID, timingSafeEqual } from "node:crypto";
import type { PairResponse } from "@clio/protocol";
import type { BrainStore } from "./storage/store.ts";

const PAIR_TTL = 10 * 60_000;
const emptyHash = Buffer.alloc(32);

function hash(value: string): Buffer {
  return createHash("sha256").update(value).digest();
}

export type PairResult =
  | { status: "paired"; response: PairResponse }
  | { status: "not_primary" | "invalid_code" };

export class DeviceAuth {
  readonly #store: BrainStore;
  readonly #now: () => number;

  constructor(store: BrainStore, now = Date.now) {
    this.#store = store;
    this.#now = now;
  }

  issueCode(): string | undefined {
    return this.#store.transaction(() => {
      if (this.#store.node().role !== "primary") return undefined;
      const code = randomBytes(16).toString("base64url");
      const now = this.#now();
      this.#store.savePairCode(hash(code), now, now + PAIR_TTL);
      return code;
    });
  }

  pair(code: string, deviceName: string): PairResult {
    return this.#store.transaction(() => {
      const { role, nodeId, epoch } = this.#store.node();
      if (role !== "primary") return { status: "not_primary" };
      const now = this.#now();
      const candidate = hash(code);
      let matched: Uint8Array | undefined;
      for (const storedHash of this.#store.validPairHashes(now)) {
        if (timingSafeEqual(storedHash, candidate)) matched = storedHash;
      }
      if (!matched) return { status: "invalid_code" };

      const deviceId = randomUUID();
      const deviceToken = `${deviceId}.${randomBytes(32).toString("base64url")}`;
      this.#store.consumePairCode(matched, now);
      this.#store.insertDevice(deviceId, deviceName.trim(), hash(deviceToken), now);
      return { status: "paired", response: { deviceId, deviceToken, nodeId, epoch } };
    });
  }

  authenticate(header: string | undefined): string | undefined {
    const match = /^Bearer ([0-9a-f-]{36})\.[a-zA-Z0-9_-]{43}$/i.exec(header ?? "");
    const id = match?.[1];
    if (!id) return undefined;
    const stored = this.#store.deviceTokenHash(id);
    const token = match[0].slice("Bearer ".length);
    const valid = timingSafeEqual(hash(token), stored ?? emptyHash);
    return valid && stored ? id : undefined;
  }

  revoke(deviceId: string): "revoked" | "not_found" | "not_primary" {
    return this.#store.transaction(() => {
      if (this.#store.node().role !== "primary") return "not_primary";
      return this.#store.revokeDevice(deviceId, this.#now()) ? "revoked" : "not_found";
    });
  }
}

export class PairRateLimit {
  readonly #now: () => number;
  #failures: { ip: string; at: number }[] = [];

  constructor(now = Date.now) {
    this.#now = now;
  }

  isBlocked(ip: string): boolean {
    const cutoff = this.#now() - PAIR_TTL;
    this.#failures = this.#failures.filter(({ at }) => at > cutoff);
    return this.#failures.length >= 50 || this.#failures.filter((failure) => failure.ip === ip).length >= 5;
  }

  fail(ip: string): void {
    if (!this.isBlocked(ip)) this.#failures.push({ ip, at: this.#now() });
  }
}
