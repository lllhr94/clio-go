import eslint from "@eslint/js";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["**/node_modules/**", "data/**", "probes/**"] },
  {
    files: ["brain/**/*.ts", "protocol/**/*.ts"],
    extends: [eslint.configs.recommended, ...tseslint.configs.recommended],
  },
  {
    files: ["brain/**/*.ts", "protocol/**/*.ts"],
    ignores: ["brain/src/engine/**"],
    rules: {
      "no-restricted-imports": ["error", {
        patterns: ["@earendil-works/*"],
      }],
    },
  },
);
