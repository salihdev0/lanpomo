import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [tailwindcss()],
  build: {
    manifest: true,
    outDir: "internal/ui/static/assets",
    emptyOutDir: true,
    rollupOptions: {
      input: {
        app: "web/app.js",
      },
      output: {
        entryFileNames: "[name].js",
        chunkFileNames: "[name].js",
        assetFileNames: "[name][extname]",
      },
    },
  },
  server: {
    port: 5173,
    strictPort: false,
  },
});
