export const APPLICATION_ID = 0x434c494f;

export const migrations = [
  {
    version: 1,
    sql: `
      CREATE TABLE nodes (
        local INTEGER PRIMARY KEY CHECK (local = 1),
        node_id TEXT NOT NULL UNIQUE,
        epoch INTEGER NOT NULL CHECK (epoch >= 0),
        role TEXT NOT NULL CHECK (role IN ('primary', 'standby'))
      ) STRICT;
      CREATE TABLE assistants (
        id TEXT PRIMARY KEY
      ) STRICT;
      CREATE TABLE sessions (
        id TEXT PRIMARY KEY,
        assistant_id TEXT NOT NULL REFERENCES assistants(id),
        created_at INTEGER NOT NULL,
        updated_at INTEGER NOT NULL
      ) STRICT;
      CREATE INDEX sessions_by_update ON sessions(updated_at DESC, id);

      CREATE TABLE events (
        seq INTEGER PRIMARY KEY AUTOINCREMENT,
        at INTEGER NOT NULL,
        payload TEXT NOT NULL CHECK (json_valid(payload))
      ) STRICT;
      CREATE TABLE messages (
        id TEXT PRIMARY KEY,
        session_id TEXT NOT NULL REFERENCES sessions(id),
        created_seq INTEGER NOT NULL UNIQUE REFERENCES events(seq),
        role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
        status TEXT NOT NULL CHECK (status IN ('generating', 'completed', 'failed', 'stopped')),
        text TEXT NOT NULL,
        created_at INTEGER NOT NULL,
        finished_at INTEGER,
        reason TEXT,
        prompt_prefix TEXT
      ) STRICT;
      CREATE INDEX messages_by_session ON messages(session_id, created_seq);
      CREATE UNIQUE INDEX one_active_turn ON messages(session_id) WHERE status = 'generating';

      CREATE TABLE receipts (
        id TEXT PRIMARY KEY,
        command_hash BLOB NOT NULL CHECK (length(command_hash) = 32),
        payload TEXT NOT NULL CHECK (json_valid(payload))
      ) STRICT;

      CREATE TABLE devices (
        id TEXT PRIMARY KEY,
        name TEXT NOT NULL,
        token_hash BLOB NOT NULL CHECK (length(token_hash) = 32),
        created_at INTEGER NOT NULL,
        revoked_at INTEGER
      ) STRICT;
      CREATE TABLE pairing_codes (
        code_hash BLOB PRIMARY KEY CHECK (length(code_hash) = 32),
        expires_at INTEGER NOT NULL,
        used_at INTEGER
      ) STRICT;

      CREATE TABLE memories (
        id TEXT PRIMARY KEY,
        assistant_id TEXT NOT NULL REFERENCES assistants(id),
        text TEXT NOT NULL,
        status TEXT NOT NULL CHECK (status IN ('proposed', 'confirmed')),
        source_message_id TEXT NOT NULL REFERENCES messages(id),
        created_at INTEGER NOT NULL,
        updated_at INTEGER NOT NULL,
        confirmed_at INTEGER,
        UNIQUE (assistant_id, text)
      ) STRICT;
      CREATE INDEX confirmed_memories ON memories(assistant_id, confirmed_at, id)
        WHERE status = 'confirmed';

      CREATE TABLE model_usage (
        id INTEGER PRIMARY KEY,
        message_id TEXT NOT NULL REFERENCES messages(id),
        purpose TEXT NOT NULL CHECK (purpose IN ('chat', 'memory')),
        input_tokens INTEGER NOT NULL,
        output_tokens INTEGER NOT NULL,
        cache_read_tokens INTEGER NOT NULL,
        cache_write_tokens INTEGER NOT NULL,
        total_tokens INTEGER NOT NULL
      ) STRICT;
    `,
  },
  {
    version: 2,
    sql: `
      ALTER TABLE sessions ADD COLUMN provider TEXT NOT NULL DEFAULT 'deepseek'
        CHECK (provider IN ('deepseek', 'codex'));

      CREATE TABLE model_keys (
        provider TEXT PRIMARY KEY CHECK (provider = 'deepseek'),
        ciphertext BLOB NOT NULL,
        last_four TEXT NOT NULL CHECK (length(last_four) = 4),
        set_at INTEGER NOT NULL
      ) STRICT;

      CREATE TABLE model_defaults (
        assistant_scope TEXT PRIMARY KEY,
        provider TEXT NOT NULL CHECK (provider IN ('deepseek', 'codex')),
        model TEXT NOT NULL
      ) STRICT;
    `,
  },
] as const;
