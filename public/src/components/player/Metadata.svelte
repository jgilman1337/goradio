<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	export let elements: PlayerElements = {};

	let listeningTime!: HTMLDivElement;
	let lagTime!: HTMLDivElement;
	let bufferTime!: HTMLDivElement;
	let lagDebug!: HTMLDivElement;
	let metadata!: HTMLPreElement;
	let streamMetadataQueue!: HTMLTableSectionElement;
	let metadataQueue!: HTMLDivElement;

	$: elements.listeningTime = listeningTime;
	$: elements.lag = lagTime;
	$: elements.buffer = bufferTime;
	$: elements.lagDebug = lagDebug;
	$: elements.metadata = metadata;
	$: elements.streamMetadataQueue = streamMetadataQueue;
	$: elements.metadataQueue = metadataQueue;
</script>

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
