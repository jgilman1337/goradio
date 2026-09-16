<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	let {
		alt = "Album Artwork",
		elements = {},
	}: {
		/** The alt text of the artwork image. */
		alt?: string;
		/** The DOM elements exposed to the runtime. */
		elements?: PlayerElements;
	} = $props();

	/** Cover container exposed to the playback runtime. */
	let cover!: HTMLDivElement;

	/** Artwork image exposed to the playback runtime. */
	let artwork!: HTMLImageElement;

	/** Publish the cover and artwork elements to the shared bindings. */
	$effect(() => {
		elements.cover = cover;
		elements.artwork = artwork;
	});
</script>

<!-- The runtime controls visibility and the image source as metadata arrives. -->
<div class="cover" bind:this={cover}>
	<img class="metadata-artwork" bind:this={artwork} {alt} hidden />
</div>

<style>
	.cover {
		position: relative;
		width: 100%;
		height: 100%;
		border-radius: 0.5rem;
		background: var(--player-panel);
		overflow: hidden;
		cursor: pointer;
	}

	.metadata-artwork {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
		transition: filter 0.2s ease;
	}

	:global(.cover.is-buffering .metadata-artwork) {
		filter: blur(0.85rem);
		transform: scale(1.04);
	}
</style>
