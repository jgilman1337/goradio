<script lang="ts">
	import type { PlayerElements, PlayerState } from "@/components/player/types";

	let {
		state = "idle",
		onToggle = () => {},
		elements = {},
	}: {
		/** The current state of the player. */
		state?: PlayerState;
		/** The function to call when the play/pause button is clicked. */
		onToggle?: () => void;
		/** The DOM elements exposed to the runtime. */
		elements?: PlayerElements;
	} = $props();

	/** Play/pause button exposed to the playback runtime. */
	let playButton: HTMLButtonElement;

	/** Publish the button element to the shared bindings. */
	$effect(() => {
		elements.playButton = playButton;
	});
</script>

<!-- The runtime can update this button while reconnecting or buffering. -->
<button
	bind:this={playButton}
	class="play-btn"
	class:playing={state === "playing" || state === "buffering"}
	type="button"
	onclick={onToggle}
	aria-label={state === "playing" ? "Pause" : "Play"}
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
