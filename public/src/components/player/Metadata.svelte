<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	let {
		elements = {},
	}: {
		/** The DOM elements exposed to the runtime. */
		elements?: PlayerElements;
	} = $props();

	/** Total listening time display. */
	let listeningTime!: HTMLDivElement;

	/** Stream boundary lag display. */
	let lagTime!: HTMLDivElement;

	/** Buffered audio duration display. */
	let bufferTime!: HTMLDivElement;

	/** Optional diagnostic output display. */
	let lagDebug!: HTMLDivElement;

	/** Current raw metadata display. */
	let metadata!: HTMLPreElement;

	/** Buffered stream metadata table body. */
	let streamMetadataQueue!: HTMLTableSectionElement;

	/** Upcoming song queue container. */
	let metadataQueue!: HTMLDivElement;

	/** Publish metadata targets to the shared bindings. */
	$effect(() => {
		elements.listeningTime = listeningTime;
		elements.lag = lagTime;
		elements.buffer = bufferTime;
		elements.lagDebug = lagDebug;
		elements.metadata = metadata;
		elements.streamMetadataQueue = streamMetadataQueue;
		elements.metadataQueue = metadataQueue;
	});
</script>

<!-- Diagnostics are kept collapsed until a listener requests them. -->
<div class="metadata-info">
	<details class="metadata-details">
		<summary>Stream metadata</summary>
		<div class="current-time">
			<div class="current-time-item">
				<div class="current-time-label">Current Time</div>
				<div bind:this={listeningTime} class="current-time-value">00:00.0</div>
			</div>
			<div class="current-time-item">
				<div class="current-time-label">Lag</div>
				<div bind:this={lagTime} class="current-time-value">0.0s</div>
			</div>
			<div class="current-time-item">
				<div class="current-time-label">Buffer</div>
				<div bind:this={bufferTime} class="current-time-value">0.0s</div>
			</div>
		</div>
		<div bind:this={lagDebug} class="lag-debug"></div>
		<pre bind:this={metadata} class="metadata"></pre>
		<table>
			<tbody bind:this={streamMetadataQueue}></tbody>
		</table>
	</details>
	<div class="next-label">Up next</div>
	<div bind:this={metadataQueue} class="next"></div>
</div>

<style>
	.metadata-info {
		min-height: 0;
	}

	.current-time {
		display: flex;
		justify-content: center;
		flex-wrap: wrap;
		gap: 2rem 3rem;
		padding: 0.75rem 0;
		color: var(--player-muted);
		font:
			0.8rem/1.4 ui-monospace,
			SFMono-Regular,
			Menlo,
			monospace;
		text-align: center;
	}

	.current-time-item {
		min-width: 6rem;
	}

	.current-time-label {
		color: var(--player-text);
		font-weight: 600;
	}

	.current-time-value {
		margin-top: 0.35rem;
		font-size: 1rem;
	}

	.lag-debug {
		margin-top: 0.35rem;
		color: var(--player-muted);
		font:
			0.75rem/1.45 ui-monospace,
			SFMono-Regular,
			Menlo,
			monospace;
		text-align: center;
		white-space: pre-wrap;
	}

	.metadata-details {
		margin-top: 2rem;
		color: var(--player-muted);
		font-size: 0.8rem;
	}

	.metadata-details summary {
		cursor: pointer;
		letter-spacing: 0.04em;
		text-transform: uppercase;
	}

	.metadata {
		margin-top: 0.75rem;
		padding: 1rem;
		border-radius: 0.35rem;
		background: var(--player-panel);
		overflow-x: auto;
		color: var(--player-text);
		font:
			0.85rem/1.45 ui-monospace,
			SFMono-Regular,
			Menlo,
			monospace;
		white-space: pre-wrap;
		word-break: break-word;
	}

	.next-label {
		margin: 2.25rem 0 0.75rem;
		color: var(--player-muted);
		font-size: 0.8rem;
		letter-spacing: 0.04em;
		text-transform: uppercase;
	}

	.next {
		display: flex;
		gap: 0.75rem;
		overflow-x: auto;
	}

	:global(.slot) {
		display: flex;
		flex-direction: column;
		flex-shrink: 0;
	}

	:global(.tile) {
		width: 4.5rem;
		aspect-ratio: 1;
		border-radius: 0.35rem;
		background: var(--player-panel);
		overflow: hidden;
	}

	:global(.tile img) {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}

	:global(.tile-more) {
		display: flex;
		align-items: center;
		justify-content: center;
		padding: 0.4rem;
		color: var(--player-muted);
		font-size: 0.75rem;
		line-height: 1.25;
		text-align: center;
	}

	:global(.tile-title) {
		width: 4.5rem;
		margin-top: 0.35rem;
		overflow: hidden;
		color: var(--player-muted);
		font-size: 0.7rem;
		white-space: nowrap;
	}

	:global(.tile-title-inner),
	:global(.tile-title-copy) {
		display: inline-block;
	}

	:global(.tile-title-copy) {
		padding-right: 1.25rem;
	}
</style>
