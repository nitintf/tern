import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv, type Plugin } from "vite";
import { parse as parseYaml } from "yaml";

// Turns each .yml file into a JS module exporting its parsed contents, so
// translations can live in YAML next to the feature that uses them.
function yaml(): Plugin {
  return {
      name: "tern:yaml",
      transform(code, id) {
        if (!/\.ya?ml$/.test(id)) return;
        return { code: `export default ${JSON.stringify(parseYaml(code))};`, map: null };
      },
    };
  }

  export default defineConfig(({ mode }) => {
    // .env, .env.local and .env.[mode] from this folder. An empty prefix
    // loads every key, including TERN_API_URL, which stays out of the
    // bundle because only VITE_* keys are exposed to the browser.
    const env = loadEnv(mode, import.meta.dirname, "");

    // The app calls the API under /api on its own origin, so the session
    // cookie is first-party and no CORS setup is needed. In production the
    // Go binary serves the built app and mounts the API the same way.
    const apiTarget = env.TERN_API_URL || "http://localhost:8090";

    return {
    plugins: [
      // Must come before react(): it generates src/routeTree.gen.ts.
      tanstackRouter({ target: "react", autoCodeSplitting: true }),
      react(),
      tailwindcss(),
      yaml(),
    ],
    resolve: {
      alias: { "@": path.resolve(import.meta.dirname, "src") },
    },
    server: {
      port: 5173,
      proxy: {
        "/api": {
          target: apiTarget,
          rewrite: (p) => p.replace(/^\/api/, ""),
        },
      },
    },
  };
});
