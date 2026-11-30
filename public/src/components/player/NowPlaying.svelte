<script lang="ts">
	import MarqueeText from "@/components/player/MarqueeText.svelte";
	import { getPlayerStore } from "@/stores/playerStore.svelte";

	import VoteSkip from "./VoteSkip.svelte";

	/** Shared player state provided by the player root. */
	const playerStore = getPlayerStore();
</script>

<!-- Identity text marquees when title or byline is wider than the player. -->
<section class="identity" data-station-id={playerStore.stationId} aria-live="polite">
	<div class="title">
		<div class="title-text">
			<MarqueeText speedPxPerSecond={67} text={playerStore.presentation.title} />
		</div>
	</div>
	<div class="byline">
		<MarqueeText speedPxPerSecond={67} text={playerStore.presentation.byline} />
	</div>
	<VoteSkip />
</section>

<style>
	.identity {
		min-width: 0;
		width: 100%;
		max-width: 100%;
		overflow: hidden;
		margin-bottom: 2.25rem;
	}

	.title,
	.byline {
		min-width: 0;
	}

	.title {
		font-size: 1.35rem;
		font-weight: 600;
		line-height: 1.25;
	}

	.title-text {
		flex: 1 1 auto;
		min-width: 0;
		overflow: hidden;
	}

	.byline {
		margin-top: 0.3rem;
		color: var(--player-muted);
		font-size: 0.95rem;
	}
</style>
