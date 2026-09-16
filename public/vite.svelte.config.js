import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";
import { resolve } from "node:path";

export default defineConfig({
	base: "/static/",
	plugins: svelte(),
	resolve: {
		alias: {
			"@": resolve(import.meta.dirname, "src"),
		},
	},
	build: {
		outDir: "dist-svelte-spike",
		emptyOutDir: true,
		rollupOptions: {
			input: {
				player: resolve(import.meta.dirname, "src/pages/station/player-svelte/index.html"),
			},
			output: {
				entryFileNames: "assets/[name].js",
				assetFileNames: "assets/[name][extname]",
			},
		},
	},
});
