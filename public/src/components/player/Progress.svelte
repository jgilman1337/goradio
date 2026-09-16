<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	/** Current playback position in seconds. */
	export let position: number = 0;

	/** Current track duration in seconds. */
	export let duration: number = 0;

	/** Shared DOM bindings consumed by the Icecast runtime. */
	export let elements: PlayerElements = {};

	/** Percentage used by the Svelte fallback rendering. */
	$: percentage = duration > 0 ? Math.min(100, (position / duration) * 100) : 0;

	/** Progress container exposed to the runtime. */
	let progress: HTMLDivElement;

	/** Progress fill exposed to the runtime. */
	let fill: HTMLDivElement;

	/** Elapsed-time label exposed to the runtime. */
	let elapsed: HTMLSpanElement;

	/** Duration label exposed to the runtime. */
	let durationLabel: HTMLSpanElement;

	/** Publish all progress targets to the shared bindings. */
	$: elements.progress = progress;
	$: elements.fill = fill;
	$: elements.elapsed = elapsed;
	$: elements.duration = durationLabel;
</script>

<!-- The runtime updates these values for live Icecast playback. -->
<div bind:this={progress} class="progress" aria-label="Track progress">
	<div class="bar">
		<div bind:this={fill} class="bar-fill" style={`width: ${percentage}%`}></div>
	</div>
	<div class="times">
		<span bind:this={elapsed}>
			{Math.floor(position / 60)}:{String(Math.floor(position % 60)).padStart(2, "0")}
		</span>
		<span bind:this={durationLabel}>
			{Math.floor(duration / 60)}:{String(Math.floor(duration % 60)).padStart(2, "0")}
		</span>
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
