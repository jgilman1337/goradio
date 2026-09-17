<script lang="ts">
	import MarqueeText from "@/components/player/MarqueeText.svelte";

	import DownloadBtn from "./DownloadBtn.svelte";

	let {
		stationId = "",
		title = "",
		byline = "",
	}: {
		/** Station identifier associated with the current player. */
		stationId?: string;
		/** Current title from the presentation snapshot. */
		title?: string;
		/** Current artist/album or status byline. */
		byline?: string;
	} = $props();

	const onClickDownload = () => {};
</script>

<!-- Identity text marquees when title or byline is wider than the player. -->
<section class="identity" data-station-id={stationId} aria-live="polite">
	<div class="title">
		<div class="title-text">
			<MarqueeText speedPxPerSecond={67} text={title} />
		</div>
		<DownloadBtn
			size="3em"
			colorOuter="#000"
			colorInner="#FFF"
			colorOuterHover="var(--player-accent)"
			onClick={onClickDownload}
		/>
	</div>
	<div class="byline">
		<MarqueeText speedPxPerSecond={67} text={byline} />
	</div>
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
