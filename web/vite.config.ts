import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  test: { execArgv: ["--no-experimental-webstorage"] },
  server: {
    port: 5173,
    strictPort: true,
    proxy: Object.fromEntries(
      ["/admin", "/console"].map((path) => [
        path,
        { target: "http://127.0.0.1:8090", changeOrigin: true },
      ]),
    ),
  },
});
