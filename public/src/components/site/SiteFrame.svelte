<script lang="ts">
	import type { Snippet } from "svelte";

	import { appRoute } from "@/app/router.svelte";

	let {
		title,
		children,
	}: {
		/** Document title for this page. */
		title: string;
		/** Page body rendered inside the shared site frame. */
		children: Snippet;
	} = $props();

	/** Pathname without a trailing slash, so nav state matches both forms. */
	const here = $derived(appRoute.path);
</script>

<svelte:head>
	<title>{title}</title>
</svelte:head>

<div class="site">
	<header class="bar">
		<a class="brand" href="/">goradio</a>
		<nav aria-label="Site">
			<a href="/" aria-current={here === "/" ? "page" : undefined}>About</a>
			<a href="/stations" aria-current={here === "/stations" ? "page" : undefined}>Stations</a>
		</nav>
	</header>
	<main>
		{@render children()}
	</main>
</div>

<style>
	.site {
		width: min(100%, 40rem);
		margin: 0 auto;
		padding: 1.25rem 1.25rem 3rem;
	}

	.bar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin-bottom: 1.5rem;
	}

	.brand {
		color: var(--player-text);
		font-size: 1.15rem;
		font-weight: 700;
		text-decoration: none;
	}

	nav {
		display: flex;
		gap: 1rem;
	}

	nav a {
		color: var(--player-muted);
		font-size: 0.95rem;
		text-decoration: none;
	}

	nav a[aria-current="page"] {
		color: var(--player-text);
		text-decoration: underline;
		text-decoration-color: var(--player-accent);
		text-underline-offset: 0.3rem;
	}
</style>
