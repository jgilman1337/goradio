<script lang="ts">
	import { getPlayerStore } from "@/stores/playerStore.svelte";

	/** Shared player state provided by the player root. */
	const playerStore = getPlayerStore();
</script>

<!-- Cover art is derived from the presentation snapshot, not the DOM. -->
<div class="cover" class:is-buffering={playerStore.presentation.buffering}>
	{#if playerStore.presentation.artworkSrc}
		<img
			class="metadata-artwork"
			alt={`${playerStore.stationName || playerStore.stationId || "goradio"} artwork`}
			src={playerStore.presentation.artworkSrc}
			hidden={playerStore.presentation.artworkHidden}
		/>
	{/if}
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

	.cover.is-buffering .metadata-artwork {
		filter: blur(0.85rem);
		transform: scale(1.04);
	}
</style>
