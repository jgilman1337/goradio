<script lang="ts">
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

<!-- Identity text is rendered from session state, not innerText writes. -->
<section class="identity" aria-live="polite">
	<div class="title">{title}</div>
	<div class="byline">{byline}</div>
</section>

<style>
	.identity {
		margin-bottom: 2.25rem;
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
