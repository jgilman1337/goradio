import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { resolve } from "node:path";

export default defineConfig(({ command }) => ({
	root:
		command === "build"
			? resolve(import.meta.dirname, "src/pages/station/player-svelte")
			: import.meta.dirname,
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
				index: resolve(import.meta.dirname, "src/pages/station/player-svelte/index.html"),
				"player-sdk": resolve(import.meta.dirname, "src/core/player/sdk-entry.ts"),
			},
			output: {
				entryFileNames: "assets/[name].js",
				assetFileNames: "assets/[name][extname]",
			},
		},
	},
}));
