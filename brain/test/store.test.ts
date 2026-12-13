import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { expect, it } from "vitest";
import { BrainStore } from "../src/storage/store.ts";

it("reopens a stable node and uses a versioned WAL database", () => {
  const directory = mkdtempSync(join(tmpdir(), "clio-store-"));
  const filename = join(directory, "brain.sqlite");
  try {
    let store = new BrainStore(filename);
    const initial = store.node();
    expect(initial).toMatchObject({ epoch: 0, role: "standby" });
    const primary = store.transaction(() => store.promote());
    store.close();
    store = new BrainStore(filename);
    expect(store.node()).toEqual({ ...primary, nodeId: initial.nodeId, epoch: 1, role: "primary" });
    store.close();
    using db = new DatabaseSync(filename);
    expect(db.prepare("PRAGMA journal_mode").get()).toMatchObject({ journal_mode: "wal" });
    expect(db.prepare("PRAGMA user_version").get()).toMatchObject({ user_version: 1 });
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
});

it("leaves foreign schemas and corrupt files intact", () => {
  const directory = mkdtempSync(join(tmpdir(), "clio-foreign-"));
  try {
    const foreign = join(directory, "foreign.sqlite");
    const db = new DatabaseSync(foreign);
    db.exec("CREATE TABLE unrelated (id); INSERT INTO unrelated VALUES (7); PRAGMA user_version = 4");
    db.close();
    const original = readFileSync(foreign);
    expect(() => new BrainStore(foreign)).toThrow("does not belong");
    expect(readFileSync(foreign)).toEqual(original);
    const bad = join(directory, "bad.sqlite");
    const corrupt = Buffer.from("not a database");
    writeFileSync(bad, corrupt);
    expect(() => new BrainStore(bad)).toThrow();
    expect(readFileSync(bad)).toEqual(corrupt);
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
});
