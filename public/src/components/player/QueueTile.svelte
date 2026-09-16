<script lang="ts">
	import MarqueeText from "@/components/player/MarqueeText.svelte";

	let {
		title = "Untitled",
		artworkSrc = "",
	}: {
		/** Display title for the queued song. */
		title?: string;
		/** Artwork URL for the queued song, when available. */
		artworkSrc?: string;
	} = $props();
</script>

<div class="slot">
	<div class="tile">
		{#if artworkSrc}
			<img src={artworkSrc} alt={title} />
		{/if}
	</div>
	<div class="tile-title">
		<MarqueeText speedPxPerSecond={24} text={title} />
	</div>
</div>

<style>
	.slot {
		display: flex;
		flex-direction: column;
		flex-shrink: 0;
		min-width: 0;
		width: 3.5rem;
	}

	.tile {
		width: 3.5rem;
		aspect-ratio: 1;
		border-radius: 0.35rem;
		background: var(--player-panel);
		overflow: hidden;
	}

	.tile img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}

	.tile-title {
		width: 3.5rem;
		min-width: 0;
		margin-top: 0.35rem;
		color: var(--player-muted);
		font-size: 0.7rem;
	}
</style>
