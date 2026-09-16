<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	let {
		elements = {},
	}: {
		/** The DOM elements exposed to the runtime. */
		elements?: PlayerElements;
	} = $props();

	/** Progress container exposed to the runtime. */
	let progress: HTMLDivElement;

	/** Progress fill exposed to the runtime. */
	let fill: HTMLDivElement;

	/** Elapsed-time label exposed to the runtime. */
	let elapsed: HTMLSpanElement;

	/** Duration label exposed to the runtime. */
	let durationLabel: HTMLSpanElement;

	/** Publish progress targets so the runtime can write fill and times. */
	$effect(() => {
		elements.progress = progress;
		elements.fill = fill;
		elements.elapsed = elapsed;
		elements.duration = durationLabel;
	});
</script>

<!-- The runtime updates elapsed, duration, and fill once audible playback starts. -->
<div bind:this={progress} class="progress" aria-label="Track progress">
	<div class="bar">
		<div bind:this={fill} class="bar-fill"></div>
	</div>
	<div class="times">
		<span bind:this={elapsed}>--:--</span>
		<span bind:this={durationLabel}>--:--</span>
	</div>
</div>

<style>
	.progress {
		margin-bottom: 1.25rem;
	}

	.bar {
		height: 0.35rem;
		border-radius: 999px;
		background: var(--player-track);
		overflow: hidden;
	}

	.bar-fill {
		height: 100%;
		width: 0;
		background: var(--player-accent);
	}

	.times {
		display: flex;
		justify-content: space-between;
		margin-top: 0.4rem;
		color: var(--player-muted);
		font-size: 0.8rem;
		font-variant-numeric: tabular-nums;
	}
</style>
