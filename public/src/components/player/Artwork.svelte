<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	/** Artwork URL supplied by the player runtime. */
	export let src: string = "";

	/** Accessible description for the artwork image. */
	export let alt: string = "Album Artwork";

	/** Shared DOM bindings consumed by the Icecast runtime. */
	export let elements: PlayerElements = {};

	/** Cover container exposed to the playback runtime. */
	let cover!: HTMLDivElement;

	/** Artwork image exposed to the playback runtime. */
	let artwork!: HTMLImageElement;

	/** Publish the cover and artwork elements to the shared bindings. */
	$: elements.cover = cover;
	$: elements.artwork = artwork;
</script>

<!-- The runtime controls visibility and the image source as metadata arrives. -->
<div class="cover">
	<img class="metadata-artwork" {src} {alt} hidden={!src} />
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
