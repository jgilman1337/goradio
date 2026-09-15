import { defineConfig } from "vite";
import { resolve } from "node:path";

export default defineConfig({
	base: "/static/",
	build: {
		outDir: "dist",
		emptyOutDir: true,
		rollupOptions: {
			input: {
				index: resolve(import.meta.dirname, "src/pages/station/player/index.html"),
				player: resolve(import.meta.dirname, "src/pages/station/player/main.js"),
			},
			output: {
				entryFileNames: "assets/[name].js",
				assetFileNames: "assets/[name][extname]",
			},
		},
	},
});
