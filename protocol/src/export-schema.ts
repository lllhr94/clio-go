import { mkdirSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { toJSONSchema } from "zod";
import { clientMessageSchema, pairErrorSchema, pairRequestSchema, pairResponseSchema, serverMessageSchema } from "./index.ts";

const output = process.argv[2];
if (!output) {
  console.error("Usage: pnpm protocol:schema <output-directory>");
  process.exit(1);
}

const schemas = {
  "client-message": clientMessageSchema,
  "server-message": serverMessageSchema,
  "pair-request": pairRequestSchema,
  "pair-response": pairResponseSchema,
  "pair-error": pairErrorSchema,
};

mkdirSync(output, { recursive: true });
for (const [name, schema] of Object.entries(schemas)) {
  const document = toJSONSchema(schema, { target: "draft-2020-12", io: "input" });
  writeFileSync(resolve(output, `${name}.json`), `${JSON.stringify(document, null, 2)}\n`);
}
