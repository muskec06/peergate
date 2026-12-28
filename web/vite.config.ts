import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  build: {
    // Embedded into the binary by internal/web.
    outDir: "../internal/web/dist",
    emptyOutDir: true,
    // The Content-Security-Policy allows no data: scripts or fonts.
    assetsInlineLimit: 0,
  },
  server: {
    // npm run dev, with "peergate serve" running beside it.
    proxy: { "/api": "http://127.0.0.1:8480" },
  },
  test: { environment: "jsdom", setupFiles: "src/test-setup.ts" },
});
