import { resolve } from "node:path";

import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

export default defineConfig(({ command }) => ({
	root: command === "build" ? resolve(import.meta.dirname, "src") : import.meta.dirname,
	base: command === "build" ? "/static/" : "/",
	plugins: svelte({
		configFile: resolve(import.meta.dirname, "svelte.config.js"),
	}),
	resolve: {
		alias: {
			"@": resolve(import.meta.dirname, "src"),
		},
	},
	server: {
		port: 5173,
		strictPort: false,
		open: false,
		proxy: {
			"/stations": {
				target: "http://localhost:9999",
				changeOrigin: true,
				ws: true,
			},
			"/version": {
				target: "http://localhost:9999",
				changeOrigin: true,
			},
		},
	},
	build: {
		outDir: resolve(import.meta.dirname, "dist"),
		emptyOutDir: true,
		rollupOptions: {
			input: {
				"pages/home/index": resolve(import.meta.dirname, "src/pages/home/index.html"),
				"pages/stations/index": resolve(import.meta.dirname, "src/pages/stations/index.html"),
				"pages/station/index": resolve(import.meta.dirname, "src/pages/station/index.html"),
				"pages/station/player/index": resolve(import.meta.dirname, "src/pages/station/player/index.html"),
				"player-sdk": resolve(import.meta.dirname, "src/core/player/sdk-entry.ts"),
			},
			output: {
				entryFileNames: "assets/[name].js",
				assetFileNames: "assets/[name][extname]",
			},
		},
	},
}));
