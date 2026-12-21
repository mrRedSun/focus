import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// In development the Go server runs on :8080 with 127.0.0.1/32 as a trusted
// proxy; the dev server plays the forward-auth proxy and adds the headers.
const devUser = process.env.FOCUS_DEV_USER ?? "dev";
const devClientIP = process.env.FOCUS_DEV_CLIENT_IP ?? "10.20.0.20";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { "@": path.resolve(import.meta.dirname, "src") },
  },
  build: {
    outDir: "../internal/webui/dist",
    emptyOutDir: true,
  },
  server: {
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8080",
        headers: { "Remote-User": devUser, "X-Forwarded-For": devClientIP },
      },
    },
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    css: false,
  },
});
