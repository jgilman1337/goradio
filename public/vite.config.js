import { resolve } from "node:path";

import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

export default defineConfig(({ command }) => ({
	root: resolve(import.meta.dirname, "src"),
	base: command === "build" ? "/static/" : "/",
	plugins: svelte({
		configFile: resolve(import.meta.dirname, "svelte.config.js"),
	}),
	resolve: {
		alias: {
			"@": resolve(import.meta.dirname, "src"),
		},
	},
	publicDir: resolve(import.meta.dirname, "pwa"),
	server: {
		port: 5173,
		strictPort: false,
		open: false,
		proxy: {
			"/stations": {
				target: "http://localhost:9999",
				changeOrigin: true,
				ws: true,
				// Top-level visits stay on this dev server. Frames, streams, and JSON stay on Go.
				bypass(request) {
					const dest = request.headers["sec-fetch-dest"];
					const accept = request.headers.accept ?? "";
					if (dest === "document" || (dest !== "iframe" && accept.includes("text/html"))) {
						return "/index.html";
					}
				},
			},
			"/version": {
				target: "http://localhost:9999",
				changeOrigin: true,
			},
			// The framed player document is Go's built page. Its scripts live under /static.
			"/static": {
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
				shell: resolve(import.meta.dirname, "src/index.html"),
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
