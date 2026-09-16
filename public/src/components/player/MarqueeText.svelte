<script lang="ts">
	import { onMount } from "svelte";

	let {
		text = "",
		speedPxPerSecond = 4,
		pauseMs = 3000,
	}: {
		/** Visible string that marquees when it overflows the viewport. */
		text?: string;
		/** Base marquee speed before size-based adaptation. */
		speedPxPerSecond?: number;
		/** Delay before each marquee movement begins. */
		pauseMs?: number;
	} = $props();

	/** Clip rectangle whose bounding box is the marquee viewport. */
	let viewport: HTMLDivElement | undefined;

	/** Row that slides by one copy width after the opening pause. */
	let track: HTMLSpanElement | undefined;

	/** First copy whose layout width is compared to the clip box. */
	let copy: HTMLSpanElement | undefined;

	/** Whether the text overflows the clip bounding box and should marquee. */
	let overflowing = $state(false);

	/** Active pause-then-scroll animation, if the clip is overflowing. */
	let animation: Animation | undefined;

	/** Last overflow signature so layout noise does not restart the opening hold. */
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
		const nextSignature = `${text}|${Math.round(clipBox.width)}|${copy.offsetWidth}|${speedPxPerSecond}|${pauseMs}`;
		if (animation && signature === nextSignature) {
			return;
		}
		animation?.cancel();
		signature = nextSignature;
		const pauseForMS = Math.max(0, pauseMs);
		const moveMS = Math.max(1, Math.round((copy.offsetWidth / Math.max(0.1, speedPxPerSecond)) * 1000));
		const duration = pauseForMS + moveMS;
		animation = track.animate(
			[
				{ transform: "translateX(0%)", offset: 0, easing: "linear" },
				{ transform: "translateX(0%)", offset: pauseForMS / duration, easing: "linear" },
				{ transform: "translateX(-50%)", offset: 1, easing: "linear" },
			],
			{ duration, easing: "linear", iterations: Infinity },
		);
	};

	/** Rechecks the clip bounding box when the displayed string changes. */
	$effect(() => {
		void text;
		void speedPxPerSecond;
		void pauseMs;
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
		width: 100%;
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
		max-width: none;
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
