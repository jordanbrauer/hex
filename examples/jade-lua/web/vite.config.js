import { defineConfig } from "vite";

// Build from web/ into ../dist/web; the web provider mounts dist/web under
// /assets and view/provider injects asset().
export default defineConfig({
    publicDir: false,
    build: {
        outDir: "../dist/web",
        emptyOutDir: true,
        manifest: false,
        rollupOptions: {
            input: "resources/js/app.js",
            output: {
                entryFileNames: "js/app.js",
                chunkFileNames: "js/[name].js",
                assetFileNames: (info) =>
                    info.name?.endsWith(".css")
                        ? "css/app.css"
                        : "assets/[name][extname]",
            },
        },
    },
});
