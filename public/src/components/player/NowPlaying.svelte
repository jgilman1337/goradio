<script lang="ts">
	import type { PlayerTrack } from "@/components/player/types";
	import type { PlayerElements } from "@/components/player/types";

	export let track: PlayerTrack | null = null;
	export let elements: PlayerElements = {};

	let title: HTMLDivElement;
	let byline: HTMLDivElement;

	$: elements.title = title;
	$: elements.byline = byline;
</script>

<section class="identity" aria-live="polite">
	<div bind:this={title} id="title">{track?.title || "Connecting…"}</div>
	{#if track?.artist}
		<div bind:this={byline} id="byline">{track.artist}</div>
	{:else}
		<div bind:this={byline} id="byline"></div>
	{/if}
</section>
