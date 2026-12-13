import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { expect, it } from "vitest";
import { BrainStore } from "../src/storage/store.ts";
import { APPLICATION_ID, migrations } from "../src/storage/schema.ts";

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
    expect(db.prepare("PRAGMA user_version").get()).toMatchObject({ user_version: 2 });
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
});

it("migrates version one sessions to DeepSeek and keeps their historical events readable", () => {
  const directory = mkdtempSync(join(tmpdir(), "clio-model-migration-"));
  const filename = join(directory, "brain.sqlite");
  const legacy = { id: "old", assistantId: "default", createdAt: 1, updatedAt: 1 };
  try {
    const db = new DatabaseSync(filename);
    try {
      db.exec(`
        PRAGMA application_id = ${APPLICATION_ID};
        PRAGMA user_version = 1;
        ${migrations[0].sql}
        INSERT INTO nodes VALUES (1, 'node', 1, 'primary');
        INSERT INTO assistants VALUES ('default');
        INSERT INTO sessions VALUES ('old', 'default', 1, 1);
      `);
      db.prepare("INSERT INTO events (at, payload) VALUES (1, ?)").run(JSON.stringify({
        kind: "session.created", session: legacy,
      }));
    } finally {
      db.close();
    }
    const store = new BrainStore(filename);
    try {
      expect(store.session("old")).toEqual({ ...legacy, provider: "deepseek" });
      expect(store.eventsAfter(0, 10)[0]).toMatchObject({ kind: "session.created", session: legacy });
      expect(store.encryptedModelKey()).toBeUndefined();
    } finally {
      store.close();
    }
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
