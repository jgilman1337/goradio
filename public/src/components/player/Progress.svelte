<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	export let position: number = 0;
	export let duration: number = 0;
	export let elements: PlayerElements = {};

	$: percentage = duration > 0 ? Math.min(100, (position / duration) * 100) : 0;

	let progress: HTMLDivElement;
	let fill: HTMLDivElement;
	let elapsed: HTMLSpanElement;
	let durationLabel: HTMLSpanElement;

	$: elements.progress = progress;
	$: elements.fill = fill;
	$: elements.elapsed = elapsed;
	$: elements.duration = durationLabel;
</script>

<div bind:this={progress} class="progress" aria-label="Track progress">
	<div class="bar">
		<div bind:this={fill} class="bar-fill" style={`width: ${percentage}%`}></div>
	</div>
	<div class="times">
		<span bind:this={elapsed}>{Math.floor(position / 60)}:{String(Math.floor(position % 60)).padStart(2, "0")}</span>
		<span bind:this={durationLabel}>{Math.floor(duration / 60)}:{String(Math.floor(duration % 60)).padStart(2, "0")}</span>
	</div>
</div>
