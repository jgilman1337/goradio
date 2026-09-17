/// <reference types="vite/client" />

/**
 * Allows TypeScript to resolve Vite CSS side-effect imports.
 */
declare module "*.css";

declare module "*.svelte" {
	import type { Component } from "svelte";

	const component: Component;
	export default component;
}
