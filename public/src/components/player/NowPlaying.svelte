<script lang="ts">
	import MarqueeText from "@/components/player/MarqueeText.svelte";
	import { getPlayerStore } from "@/stores/playerStore.svelte";

	import DownloadBtn from "./DownloadBtn.svelte";
	import VoteSkip from "./VoteSkip.svelte";

	/** Shared player state provided by the player root. */
	const playerStore = getPlayerStore();

	const onClickDownload = () => {
		const stationId = playerStore.stationId;
		if (!stationId) {
			return;
		}
		const downloadURL = new URL(`/stations/${encodeURIComponent(stationId)}/download`, window.location.origin);
		window.open(downloadURL, "_blank", "noopener,noreferrer");
	};
</script>

<!-- Identity text marquees when title or byline is wider than the player. -->
<section class="identity" data-station-id={playerStore.stationId} aria-live="polite">
	<div class="title">
		<div class="title-text">
			<MarqueeText speedPxPerSecond={67} text={playerStore.presentation.title} />
		</div>
		<DownloadBtn
			size="3em"
			colorOuter="#000"
			colorInner="var(--player-text)"
			colorOuterHover="var(--player-accent)"
			disabled={!playerStore.stationId}
			onClick={onClickDownload}
		/>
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
		display: flex;
		align-items: center;
		gap: 0.5rem;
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
