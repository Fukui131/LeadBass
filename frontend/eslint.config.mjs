import next from "@next/eslint-plugin-next";
import typescriptParser from "@typescript-eslint/parser";
import { defineConfig, globalIgnores } from "eslint/config";
import reactHooks from "eslint-plugin-react-hooks";

export default defineConfig([
  globalIgnores([".next/**", "out/**", "next-env.d.ts"]),
  {
    files: ["**/*.{ts,tsx}"],
    languageOptions: { parser: typescriptParser },
    extends: [next.configs["core-web-vitals"], reactHooks.configs.flat.recommended],
  },
]);
