<script lang="ts">
	let {
		size = "24px",
		colorOuter = "#000",
		colorInner = "#FFF",
		colorOuterHover = colorOuter,
		colorInnerHover = colorInner,
		disabled = false,
		onClick = () => {},
	}: {
		size?: string;
		colorOuter?: string;
		colorInner?: string;
		colorOuterHover?: string;
		colorInnerHover?: string;
		disabled?: boolean;
		onClick?: () => void;
	} = $props();
</script>

<button
	class="download-btn"
	type="button"
	aria-label="Download current song"
	style:width={size}
	style:height={size}
	style:--download-color-outer={colorOuter}
	style:--download-color-outer-hover={colorOuterHover}
	style:--download-color-inner={colorInner}
	style:--download-color-inner-hover={colorInnerHover}
	{disabled}
	onclick={onClick}
>
	<svg viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
		<g fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="2">
			<path d="m3 12.3v7a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7" />
			<polyline points="7.9 12.3 12 16.3 16.1 12.3" data-name="Right" />
			<line x1="12" x2="12" y1="2.7" y2="14.2" />
		</g>
	</svg>
</button>

<style>
	.download-btn {
		display: flex;
		flex: 0 0 auto;
		align-items: center;
		justify-content: center;
		aspect-ratio: 1;
		background-color: var(--download-color-outer);
		color: var(--download-color-inner);
		border-radius: 50%;
		border: none;
		cursor: pointer;
		transition:
			background-color 0.1s ease-in-out,
			color 0.1s ease-in-out;
	}

	.download-btn:disabled {
		opacity: 0.5;
		cursor: not-allowed;
	}

	.download-btn:hover:not(:disabled) {
		background-color: var(--download-color-outer-hover);
		color: var(--download-color-inner-hover);
	}

	.download-btn svg {
		width: 70%;
		height: 70%;
		stroke: currentColor;
	}
</style>
