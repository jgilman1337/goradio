<script lang="ts">
	import MarqueeText from "@/components/player/MarqueeText.svelte";

	let {
		title = "",
		byline = "",
	}: {
		/** Current title from the presentation snapshot. */
		title?: string;
		/** Current artist/album or status byline. */
		byline?: string;
	} = $props();
</script>

<!-- Identity text marquees when title or byline is wider than the player. -->
<section class="identity" aria-live="polite">
	<div class="title">
		<MarqueeText speedPxPerSecond={67} text={title} />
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
	}

	.byline {
		margin-top: 0.3rem;
		color: var(--player-muted);
		font-size: 0.95rem;
	}
</style>
