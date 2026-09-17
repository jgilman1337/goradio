<script lang="ts">
	import { getPlayerStore } from "@/stores/playerStore.svelte";

	/** Shared player state provided by the player root. */
	const playerStore = getPlayerStore();
</script>

<!-- Playback chrome follows PlayerState rather than attributes written by the session. -->
<button
	class="play-btn"
	class:playing={playerStore.playbackState === "playing" || playerStore.playbackState === "buffering"}
	type="button"
	onclick={() => playerStore.toggle()}
	aria-label={playerStore.playbackState === "playing" ? "Pause" : "Play"}
>
	<span></span>
</button>

<style>
	.play-btn {
		position: absolute;
		inset: 0;
		display: flex;
		align-items: center;
		justify-content: center;
		border: 0;
		background: rgb(0 0 0 / 35%);
		cursor: pointer;
	}

	.play-btn.playing {
		background: transparent;
	}

	.play-btn.playing span {
		opacity: 0;
	}

	.play-btn span {
		display: grid;
		width: 3.5rem;
		height: 3.5rem;
		place-items: center;
		border-radius: 999px;
		background: var(--player-accent);
	}

	.play-btn span::before {
		content: "";
		width: 0;
		height: 0;
		margin-left: 0.2rem;
		border-style: solid;
		border-width: 0.55rem 0 0.55rem 0.9rem;
		border-color: transparent transparent transparent #111;
	}
</style>
