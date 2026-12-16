import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

// Example docs-site frontend build: inputs under resources/, output straight
// into the example artifact at dist/wiki-example/assets (relative to
// examples/wiki). There is no examples/wiki/public intermediate:
// content/site.toml points `hex gen docs` and `hex gen docs --serve` at the same
// directory (`assets = "../../../dist/wiki-example/assets"`, relative to
// content/), and `hex gen docs` preserves <out>/assets across the swap.
export default defineConfig({
  // Relative URLs keep lazy chunks and renderer CSS resolvable beside the
  // script at any site asset prefix (site.toml asset_prefix, default /assets/).
  base: "./",
  plugins: [tailwindcss()],
  publicDir: false,
  build: {
    outDir: "../../dist/wiki-example/assets",
    // The output lives outside this project root, so Vite needs the explicit
    // override before it will empty a previous build.
    emptyOutDir: true,
    manifest: false,
    // Keep lazy renderer chunks and preloaded CSS relative to the importing
    // bundle, so the api assets work under any site asset_prefix.
    modulePreload: false,
    rollupOptions: {
      input: {
        app: "resources/js/app.js",
        api: "resources/js/api.js",
        style: "resources/css/app.css",
      },
      output: {
        entryFileNames: "js/[name].js",
        chunkFileNames: "js/[name].js",
        assetFileNames: (info) => {
          if (info.name?.endsWith(".css")) {
            return info.name === "style.css" || info.name === "app.css"
              ? "css/app.css"
              : `css/${info.name}`;
          }
          return "assets/[name][extname]";
        },
      },
    },
  },
  test: { passWithNoTests: true },
});
