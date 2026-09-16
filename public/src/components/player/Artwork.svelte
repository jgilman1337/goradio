<script lang="ts">
	let {
		alt = "Album Artwork",
		src = "",
		hidden = true,
		buffering = false,
	}: {
		/** The alt text of the artwork image. */
		alt?: string;
		/** Cover image URL published by the playback session. */
		src?: string;
		/** Whether the image should stay hidden until artwork arrives. */
		hidden?: boolean;
		/** Whether the cover should show the startup-buffer treatment. */
		buffering?: boolean;
	} = $props();
</script>

<!-- Cover art is derived from the presentation snapshot, not the DOM. -->
<div class="cover" class:is-buffering={buffering}>
	{#if src}
		<img class="metadata-artwork" {alt} {src} {hidden} />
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
