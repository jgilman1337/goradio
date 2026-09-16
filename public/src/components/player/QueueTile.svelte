<script lang="ts">
	import { tick } from "svelte";
	import { QUEUE_MARQUEE_PAUSE_MS, QUEUE_MARQUEE_SPEED_PX_PER_SECOND } from "@/core/player/consts";

	let {
		title = "Untitled",
		artworkSrc = "",
	}: {
		/** Display title for the queued song. */
		title?: string;
		/** Artwork URL for the queued song, when available. */
		artworkSrc?: string;
	} = $props();

	/** Title overflow container used to detect marquee. */
	let titleEl: HTMLDivElement | undefined;

	/** Inner wrapper that holds one or two title copies. */
	let innerEl: HTMLSpanElement | undefined;

	/** Measured title copy used for overflow width. */
	let copyEl: HTMLSpanElement | undefined;

	/** Whether the title overflows and should marquee. */
	let marquee = $state(false);

	/** Starts a CSS-free Web Animation when the title overflows its tile. */
	$effect(() => {
		void title;
		marquee = false;
		const run: { cancelled: boolean; animation?: Animation } = { cancelled: false };
		void tick().then(() => {
			if (run.cancelled || !titleEl || !innerEl || !copyEl) {
				return;
			}
			innerEl.replaceChildren(copyEl);
			if (copyEl.scrollWidth <= titleEl.clientWidth) {
				return;
			}
			marquee = true;
			innerEl.append(copyEl.cloneNode(true));
			if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
				return;
			}
			const distance = copyEl.getBoundingClientRect().width;
			const pauseForMS = QUEUE_MARQUEE_PAUSE_MS;
			const moveMS = Math.round((distance / QUEUE_MARQUEE_SPEED_PX_PER_SECOND) * 1000);
			const duration = pauseForMS * 2 + moveMS;
			const animation = innerEl.animate(
				[
					{ transform: "translateX(0)" },
					{ transform: "translateX(0)", offset: pauseForMS / duration },
					{
						transform: `translateX(-${distance}px)`,
						offset: (pauseForMS + moveMS) / duration,
					},
					{ transform: `translateX(-${distance}px)` },
				],
				{ duration, easing: "linear", iterations: Infinity },
			);
			if (run.cancelled) {
				animation.cancel();
				return;
			}
			run.animation = animation;
		});
		return () => {
			run.cancelled = true;
			run.animation?.cancel();
		};
	});
</script>

<div class="slot">
	<div class="tile">
		{#if artworkSrc}
			<img src={artworkSrc} alt={title} />
		{/if}
	</div>
	<div bind:this={titleEl} class="tile-title" class:is-marquee={marquee} {title}>
		<span bind:this={innerEl} class="tile-title-inner">
			<span bind:this={copyEl} class="tile-title-copy">{title}</span>
		</span>
	</div>
</div>

<style>
	.slot {
		display: flex;
		flex-direction: column;
		flex-shrink: 0;
	}

	.tile {
		width: 4.5rem;
		aspect-ratio: 1;
		border-radius: 0.35rem;
		background: var(--player-panel);
		overflow: hidden;
	}

	.tile img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}

	.tile-title {
		width: 4.5rem;
		margin-top: 0.35rem;
		overflow: hidden;
		color: var(--player-muted);
		font-size: 0.7rem;
		white-space: nowrap;
	}

	.tile-title-inner,
	.tile-title-copy {
		display: inline-block;
	}

	.tile-title-copy {
		padding-right: 1.25rem;
	}
</style>
