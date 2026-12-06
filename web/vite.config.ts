import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

const i18n = (file: string) => decodeURIComponent(new URL(`./src/i18n/${file}`, import.meta.url).pathname);

// In development the API and the images come from "collector serve" on :4002.
export default defineConfig({
  // The texts are put in the chosen language by the app's own JSX runtime (src/i18n).
  plugins: [react({ jsxImportSource: "@i18n" })],
  resolve: { alias: { "@i18n/jsx-runtime": i18n("jsx-runtime.ts"), "@i18n/jsx-dev-runtime": i18n("jsx-dev-runtime.ts") } },
  server: { proxy: { "/api": "http://localhost:4002", "/images": "http://localhost:4002" } },
  build: { outDir: "dist", emptyOutDir: true, chunkSizeWarningLimit: 900 },
  test: { environment: "node" },
});
