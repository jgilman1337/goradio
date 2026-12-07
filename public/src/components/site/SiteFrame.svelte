<script lang="ts">
	import type { Snippet } from "svelte";

	import Navbar from "@/components/site/Navbar.svelte";

	let {
		title,
		children,
	}: {
		/** Document title for this page. */
		title: string;
		/** Page body rendered inside the shared site frame. */
		children: Snippet;
	} = $props();
</script>

<svelte:head>
	<title>{title}</title>
</svelte:head>

<div class="site">
	<Navbar />
	<main>
		{@render children()}
	</main>
</div>

<style>
	.site {
		width: 100%;
		min-height: 100vh;
	}

	main {
		width: min(100%, 40rem);
		margin: 0 auto;
		padding: 1.5rem 1.25rem 3rem;
	}
</style>
