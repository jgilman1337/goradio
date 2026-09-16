<script lang="ts">
	import { onMount } from "svelte";
	import { QUEUE_MARQUEE_PAUSE_MS, QUEUE_MARQUEE_SPEED_PX_PER_SECOND } from "@/core/player/consts";

	let {
		text = "",
	}: {
		/** Visible string that marquees when it overflows the viewport. */
		text?: string;
	} = $props();

	/** Clip rectangle whose bounding box is the marquee viewport. */
	let viewport: HTMLDivElement | undefined;

	/** Row that slides by one copy width after the opening pause. */
	let track: HTMLSpanElement | undefined;

	/** First copy whose layout width is compared to the clip box. */
	let copy: HTMLSpanElement | undefined;

	/** Whether the text overflows the clip bounding box and should marquee. */
	let overflowing = $state(false);

	/** Active pause-scroll-pause animation, if the clip is overflowing. */
	let animation: Animation | undefined;

	/** Last overflow signature so layout noise does not restart the 3s hold. */
	let signature = "";

	/**
	 * Reports whether content is wider than the clip element's bounding box.
	 *
	 * Uses the text's layout width, not its transformed bounding box, so a
	 * running translateX cannot look like it fits and stop the marquee.
	 */
	const contentOverflowsClip = (clip: HTMLElement, content: HTMLElement): boolean => {
		const clipBox = clip.getBoundingClientRect();
		return content.offsetWidth > clipBox.width + 0.5;
	};

	/** Recomputes overflow from the clip bounding box and runs the marquee when needed. */
	const syncMarquee = (): void => {
		if (!viewport || !track || !copy || !text) {
			overflowing = false;
			animation?.cancel();
			animation = undefined;
			signature = "";
			return;
		}
		const overflow = contentOverflowsClip(viewport, copy);
		overflowing = overflow;
		if (!overflow || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
			animation?.cancel();
			animation = undefined;
			signature = "";
			return;
		}
		const clipBox = viewport.getBoundingClientRect();
		const nextSignature = `${text}|${Math.round(clipBox.width)}|${copy.offsetWidth}`;
		if (animation && signature === nextSignature) {
			return;
		}
		animation?.cancel();
		signature = nextSignature;
		const pauseForMS = QUEUE_MARQUEE_PAUSE_MS;
		const moveMS = Math.max(1, Math.round((copy.offsetWidth / QUEUE_MARQUEE_SPEED_PX_PER_SECOND) * 1000));
		const duration = pauseForMS * 2 + moveMS;
		animation = track.animate(
			[
				{ transform: "translateX(0%)" },
				{ transform: "translateX(0%)", offset: pauseForMS / duration },
				{ transform: "translateX(-50%)", offset: (pauseForMS + moveMS) / duration },
				{ transform: "translateX(-50%)" },
			],
			{ duration, easing: "linear", iterations: Infinity },
		);
	};

	/** Rechecks the clip bounding box when the displayed string changes. */
	$effect(() => {
		void text;
		syncMarquee();
	});

	/** Rechecks the clip bounding box when the viewport is resized. */
	onMount(() => {
		if (!viewport) {
			return;
		}
		const observer = new ResizeObserver(() => {
			syncMarquee();
		});
		observer.observe(viewport);
		requestAnimationFrame(() => {
			syncMarquee();
		});
		return () => {
			animation?.cancel();
			observer.disconnect();
		};
	});
</script>

<!-- The duplicate copy stays mounted so toggling overflow does not remount the track. -->
<div bind:this={viewport} class="viewport" class:overflowing title={text}>
	<span bind:this={track} class="track">
		<span bind:this={copy} class="copy">{text}</span>
		<span class="copy" aria-hidden="true">{text}</span>
	</span>
</div>

<style>
	.viewport {
		min-width: 0;
		max-width: 100%;
		overflow: hidden;
		white-space: nowrap;
	}

	.track {
		display: flex;
		flex-direction: row;
		flex-wrap: nowrap;
		width: max-content;
		will-change: transform;
	}

	.copy {
		flex: 0 0 auto;
		max-width: none;
	}

	.viewport:not(.overflowing) .copy:last-child {
		display: none;
	}

	.viewport.overflowing .copy {
		padding-right: 1.25rem;
		box-sizing: content-box;
	}
</style>
