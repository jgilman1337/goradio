<script lang="ts">
	import { getPlayerStore } from "@/stores/playerStore.svelte";

	/** Shared player state provided by the player root. */
	const playerStore = getPlayerStore();

	/** Width applied to the heard-progress fill. */
	const fillWidth = $derived(`${Math.min(100, Math.max(0, playerStore.presentation.progressRatio * 100))}%`);
</script>

<!-- Progress is derived from session timing, not fill-element style writes. -->
<div class="progress" aria-label="Track progress">
	<div class="bar">
		<div class="bar-fill" style:width={fillWidth}></div>
	</div>
	<div class="times">
		<span>{playerStore.presentation.elapsed}</span>
		<span>{playerStore.presentation.duration}</span>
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
