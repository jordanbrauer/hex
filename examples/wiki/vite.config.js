import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

// Example docs-site frontend build: inputs under resources/, output straight
// into the example artifact at dist/wiki-example/assets (relative to
// examples/wiki). There is no examples/wiki/public intermediate:
// content/site.toml points `hex gen docs` and `hex gen docs --serve` at the same
// directory (`assets = "../../../dist/wiki-example/assets"`, relative to
// content/), and `hex gen docs` preserves <out>/assets across the swap.
export default defineConfig({
  plugins: [tailwindcss()],
  publicDir: false,
  build: {
    outDir: "../../dist/wiki-example/assets",
    // The output lives outside this project root, so Vite needs the explicit
    // override before it will empty a previous build.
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
