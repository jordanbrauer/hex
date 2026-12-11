import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

// Vite drives the frontend build for TS mode. It runs from web/: inputs
// live under web/resources/, and the build lands in ../dist/web so the
// web provider can serve it under /assets. web/public is hand-authored
// source served at / — Vite must not copy it or empty a directory that
// owns it, hence publicDir: false.
//
// Consumers who want dev-server HMR can add `server: { origin: ... }`
// here. Out of scope for the starter — production build only.
export default defineConfig({
    plugins: [tailwindcss()],
    publicDir: false,
    build: {
        outDir: "../dist/web",
        emptyOutDir: true,
        manifest: false,
        rollupOptions: {
            input: {
                app: "resources/js/app.ts",
                style: "resources/css/app.css",
            },
            output: {
                entryFileNames: "js/[name].js",
                chunkFileNames: "js/[name].js",
                assetFileNames: (info) =>
                    info.name?.endsWith(".css")
                        ? "css/app.css"
                        : "assets/[name][extname]",
            },
        },
    },
});
