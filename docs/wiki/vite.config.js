import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

// Docs-site frontend build: inputs under resources/, output to public/,
// which the content's site.toml points `hex site build`/`site serve` at
// (`assets = "../public"`).
export default defineConfig({
  plugins: [tailwindcss()],
  publicDir: false,
  build: {
    outDir: "public",
    emptyOutDir: true,
    manifest: false,
    rollupOptions: {
      input: {
        app: "resources/js/app.js",
        style: "resources/css/app.css",
      },
      output: {
        entryFileNames: "js/[name].js",
        chunkFileNames: "js/[name].js",
        assetFileNames: (info) =>
          info.name?.endsWith(".css") ? "css/app.css" : "assets/[name][extname]",
      },
    },
  },
  test: { passWithNoTests: true },
});
