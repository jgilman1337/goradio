<script lang="ts">
	let {
		elapsed = "--:--",
		duration = "--:--",
		ratio = 0,
	}: {
		/** Elapsed time label from the presentation snapshot. */
		elapsed?: string;
		/** Duration label from the presentation snapshot. */
		duration?: string;
		/** Heard position as a 0–1 fill ratio. */
		ratio?: number;
	} = $props();

	/** Width applied to the heard-progress fill. */
	const fillWidth = $derived(`${Math.min(100, Math.max(0, ratio * 100))}%`);
</script>

<!-- Progress is derived from session timing, not fill-element style writes. -->
<div class="progress" aria-label="Track progress">
	<div class="bar">
		<div class="bar-fill" style:width={fillWidth}></div>
	</div>
	<div class="times">
		<span>{elapsed}</span>
		<span>{duration}</span>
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
