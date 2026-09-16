<script lang="ts">
	import type { PlayerTrack } from "@/components/player/types";
	import type { PlayerElements } from "@/components/player/types";

	/** Current track metadata displayed by the component. */
	export let track: PlayerTrack | null = null;

	/** Shared DOM bindings consumed by the Icecast runtime. */
	export let elements: PlayerElements = {};

	/** Current title target exposed to the runtime. */
	let title: HTMLDivElement;

	/** Current artist/album target exposed to the runtime. */
	let byline: HTMLDivElement;

	/** Publish the identity targets to the shared bindings. */
	$: elements.title = title;
	$: elements.byline = byline;
</script>

<!-- The runtime may replace these values with ICY metadata. -->
<section class="identity" aria-live="polite">
	<div bind:this={title} id="title">{track?.title || "Connecting…"}</div>
	{#if track?.artist}
		<div bind:this={byline} id="byline">{track.artist}</div>
	{:else}
		<div bind:this={byline} id="byline"></div>
	{/if}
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
