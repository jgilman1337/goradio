<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	export let state: string = "idle";
	export let onToggle: () => void = () => {};
	export let elements: PlayerElements = {};

	let playButton: HTMLButtonElement;

	$: elements.playButton = playButton;
</script>

<button
	bind:this={playButton}
	class="play-btn"
	type="button"
	on:click={onToggle}
	aria-label={state === "playing" ? "Pause" : "Play"}
>
	<span class:paused={state !== "playing"}></span>
</button>
