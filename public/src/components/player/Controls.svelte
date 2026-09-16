<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	/** Current playback state used to label the control. */
	export let state: string = "idle";

	/** Callback invoked when the user requests play or pause. */
	export let onToggle: () => void = () => {};

	/** Shared DOM bindings consumed by the Icecast runtime. */
	export let elements: PlayerElements = {};

	/** Play/pause button exposed to the playback runtime. */
	let playButton: HTMLButtonElement;

	/** Publish the button element to the shared bindings. */
	$: elements.playButton = playButton;
</script>

<!-- The runtime can update this button while reconnecting or buffering. -->
<button
	bind:this={playButton}
	class="play-btn"
	type="button"
	on:click={onToggle}
	aria-label={state === "playing" ? "Pause" : "Play"}
>
	<span class:paused={state !== "playing"}></span>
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

	:global(.play-btn[hidden]) {
		display: none;
	}
</style>
