import { constants, copyFileSync, mkdirSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { idSchema } from "@clio/protocol";

export interface AssistantProfile {
  identity: string;
  persona: string;
}

export const DEFAULT_ASSISTANT = "default";

function readMarkdown(path: string): string {
  return readFileSync(path, "utf8").replaceAll("\r\n", "\n").replace(/<!--[\s\S]*?-->/g, "").trim();
}

export function loadAssistants(dataDir: string): ReadonlyMap<string, AssistantProfile> {
  const directory = join(dataDir, "assistants");
  const defaultDirectory = join(directory, DEFAULT_ASSISTANT);
  const template = fileURLToPath(new URL("../data/assistants/default/", import.meta.url));
  mkdirSync(defaultDirectory, { recursive: true, mode: 0o700 });

  for (const name of ["identity.md", "persona.md"]) {
    try {
      copyFileSync(join(template, name), join(defaultDirectory, name), constants.COPYFILE_EXCL);
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "EEXIST") throw error;
    }
  }

  const profiles = new Map<string, AssistantProfile>();
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    if (!entry.isDirectory() || !idSchema.safeParse(entry.name).success) continue;
    const folder = join(directory, entry.name);
    const identity = readMarkdown(join(folder, "identity.md"));
    const persona = readMarkdown(join(folder, "persona.md"));
    if (!identity || !persona) throw new Error("Assistant profile files must contain text.");
    profiles.set(entry.name, { identity, persona });
  }
  return profiles;
}
