<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	let {
		elements = {},
	}: {
		/** The DOM elements exposed to the runtime. */
		elements?: PlayerElements;
	} = $props();

	/** Current title target exposed to the runtime. */
	let title: HTMLDivElement;

	/** Current artist/album target exposed to the runtime. */
	let byline: HTMLDivElement;

	/** Publish the identity targets to the shared bindings. */
	$effect(() => {
		elements.title = title;
		elements.byline = byline;
	});
</script>

<!-- The runtime owns title and byline text; Svelte only provides the targets. -->
<section class="identity" aria-live="polite">
	<div bind:this={title} id="title"></div>
	<div bind:this={byline} id="byline"></div>
</section>

<style>
	.identity {
		margin-bottom: 2.25rem;
	}

	#title {
		font-size: 1.35rem;
		font-weight: 600;
		line-height: 1.25;
	}

	#byline {
		margin-top: 0.3rem;
		color: var(--player-muted);
		font-size: 0.95rem;
	}
</style>
