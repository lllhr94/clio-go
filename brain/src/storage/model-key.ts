import { createCipheriv, createDecipheriv, randomBytes, randomUUID } from "node:crypto";
import { closeSync, constants, fstatSync, openSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";

function writeAtomic(path: string, bytes: Uint8Array): void {
  const temporary = `${path}.${randomUUID()}.tmp`;
  try {
    writeFileSync(temporary, bytes, { flag: "wx", mode: 0o600, flush: true });
    renameSync(temporary, path);
  } finally {
    rmSync(temporary, { force: true });
  }
}

function readPrivate(path: string, what: string, size?: number): Buffer {
  const fd = openSync(path, constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0));
  try {
    const stat = fstatSync(fd);
    if (!stat.isFile() || (size !== undefined && stat.size !== size) || stat.size > 65_536
      || (process.platform !== "win32" && (stat.mode & 0o077) !== 0)) {
      throw new Error(`Invalid ${what} file.`);
    }
    const bytes = readFileSync(fd);
    if (size !== undefined && bytes.length !== size) throw new Error(`Invalid ${what} file.`);
    return bytes;
  } finally {
    closeSync(fd);
  }
}

const nonceLength = 12;
const tagLength = 16;
const deepSeekContext = "clio-brain:model-key:deepseek:v1";

export class ModelKeyCipher {
  readonly #path: string;
  readonly #context: Buffer;
  #key: Buffer | undefined;

  /** `context` binds the ciphertext to its purpose, so one secret cannot be passed off as another. */
  constructor(path: string, context: string = deepSeekContext) {
    this.#path = path;
    this.#context = Buffer.from(context);
  }

  #read(): Buffer {
    return readPrivate(this.#path, "model key encryption", 32);
  }

  #load(create: boolean): Buffer {
    if (this.#key) return this.#key;
    try {
      this.#key = this.#read();
    } catch (error) {
      if (!create || (error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
      // The brain service lock serializes writers to this private directory.
      const key = randomBytes(32);
      writeAtomic(this.#path, key);
      this.#key = key;
    }
    return this.#key;
  }

  encrypt(apiKey: string): Buffer {
    const nonce = randomBytes(nonceLength);
    const cipher = createCipheriv("aes-256-gcm", this.#load(true), nonce);
    cipher.setAAD(this.#context);
    const ciphertext = Buffer.concat([cipher.update(apiKey, "utf8"), cipher.final()]);
    return Buffer.concat([nonce, cipher.getAuthTag(), ciphertext]);
  }

  decrypt(bytes: Uint8Array): string {
    const decipher = createDecipheriv("aes-256-gcm", this.#load(false), bytes.subarray(0, nonceLength));
    decipher.setAAD(this.#context);
    decipher.setAuthTag(bytes.subarray(nonceLength, nonceLength + tagLength));
    return Buffer.concat([decipher.update(bytes.subarray(nonceLength + tagLength)), decipher.final()]).toString("utf8");
  }
}

/**
 * One secret in its own encrypted file in the data directory, outside the
 * database, so database replication never carries it to another node.
 */
export class SecretFile {
  readonly #path: string;
  readonly #cipher: ModelKeyCipher;

  constructor(path: string, cipher: ModelKeyCipher) {
    this.#path = path;
    this.#cipher = cipher;
  }

  read(): string | undefined {
    let bytes: Buffer;
    try {
      bytes = readPrivate(this.#path, "secret");
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code === "ENOENT") return undefined;
      throw error;
    }
    return this.#cipher.decrypt(bytes);
  }

  write(text: string): void {
    writeAtomic(this.#path, this.#cipher.encrypt(text));
  }

  remove(): void {
    rmSync(this.#path, { force: true });
  }
}
