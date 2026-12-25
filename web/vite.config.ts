import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vitest/config";

// "npm run dev" serves the frontend with hot reload and passes API calls on
// to "make serve" on :8080.
export default defineConfig({
  plugins: [vue()],
  server: { proxy: { "/api": "http://127.0.0.1:8080" } },
  build: { outDir: "dist", emptyOutDir: true, chunkSizeWarningLimit: 800 },
  test: { environment: "node" },
});
