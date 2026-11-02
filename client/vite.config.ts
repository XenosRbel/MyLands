import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const visualsModule = "virtual:pack-visuals";
const packsDir = fileURLToPath(new URL("../packs", import.meta.url));

// `base: "./"` keeps asset paths relative so the same build works when served
// by the Go server, inside a Yandex Games ZIP (index.html at the root) and in
// a Capacitor WebView.
export default defineConfig({
  plugins: [react(), {
    name: "pack-visuals",
    resolveId(id) { if (id === visualsModule) return `\0${visualsModule}`; },
    load(id) {
      if (id !== `\0${visualsModule}`) return;
      const visuals = readdirSync(packsDir, { withFileTypes: true })
        .filter((entry) => entry.isDirectory()).sort((a, b) => a.name.localeCompare(b.name))
        .flatMap((entry) => {
          const path = resolve(packsDir, entry.name, "pack.json");
          if (!existsSync(path)) return [];
          this.addWatchFile(path);
          const pack = JSON.parse(readFileSync(path, "utf8"));
          return [{ id: pack.id, art: pack.theme?.art, raceArt: pack.theme?.raceArt, cityGateArt: pack.ui?.cityGateArt }];
        });
      return `export default ${JSON.stringify(visuals)};`;
    },
  }],
  base: "./",
  server: {
    port: 5173,
    proxy: { "/api": "http://127.0.0.1:8080", "/packs": "http://127.0.0.1:8080" },
  },
  build: { target: "es2022", sourcemap: false, chunkSizeWarningLimit: 600 },
  test: { environment: "jsdom" },
});
