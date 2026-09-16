<script lang="ts">
	import QueueTile from "@/components/player/QueueTile.svelte";
	import type { PlayerQueueItem, PlayerStreamMetadataRow } from "@/core/player/types";

	let {
		listeningTime = "00:00.0",
		lag = "0.0s",
		buffer = "0.0s",
		lagDebug = "",
		metadataText = "",
		streamMetadata = [],
		queue = [],
		extraQueueCount = 0,
	}: {
		/** Total listening clock. */
		listeningTime?: string;
		/** Boundary lag label. */
		lag?: string;
		/** Buffered audio label. */
		buffer?: string;
		/** Diagnostic live-edge line. */
		lagDebug?: string;
		/** Formatted current metadata block. */
		metadataText?: string;
		/** Buffered-ahead metadata rows. */
		streamMetadata?: PlayerStreamMetadataRow[];
		/** Upcoming songs shown in the queue. */
		queue?: PlayerQueueItem[];
		/** Songs omitted from the queue strip. */
		extraQueueCount?: number;
	} = $props();
</script>

<!-- Diagnostics and the upcoming queue render from the presentation snapshot. -->
<div class="metadata-info">
	<details class="metadata-details">
		<summary>Stream metadata</summary>
		<div class="current-time">
			<div class="current-time-item">
				<div class="current-time-label">Current Time</div>
				<div class="current-time-value">{listeningTime}</div>
			</div>
			<div class="current-time-item">
				<div class="current-time-label">Lag</div>
				<div class="current-time-value">{lag}</div>
			</div>
			<div class="current-time-item">
				<div class="current-time-label">Buffer</div>
				<div class="current-time-value">{buffer}</div>
			</div>
		</div>
		<div class="lag-debug">{lagDebug}</div>
		<pre class="metadata">{metadataText}</pre>
		<table>
			<thead>
				<tr>
					<th class="time">Update Time</th>
					<th>Buffered ahead</th>
				</tr>
			</thead>
			<tbody>
				{#each streamMetadata as row (row.time + row.metadata)}
					<tr>
						<td class="time">{row.time}</td>
						<td>
							<pre class="metadata">{row.metadata}</pre>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</details>
	<div class="next-label">Up next</div>
	<div class="next">
		{#each queue as song (song.title + song.artworkSrc)}
			<QueueTile title={song.title} artworkSrc={song.artworkSrc} />
		{/each}
		{#if extraQueueCount > 0}
			<div class="slot">
				<div class="tile tile-more">+ {extraQueueCount} more</div>
			</div>
		{/if}
	</div>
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
		min-width: 0;
		gap: 0.75rem;
		overflow: hidden;
	}

	.slot {
		display: flex;
		flex-direction: column;
		flex-shrink: 0;
	}

	.tile {
		width: 3.5rem;
		aspect-ratio: 1;
		border-radius: 0.35rem;
		background: var(--player-panel);
		overflow: hidden;
	}

	.tile-more {
		display: flex;
		align-items: center;
		justify-content: center;
		padding: 0.4rem;
		color: var(--player-muted);
		font-size: 0.75rem;
		line-height: 1.25;
		text-align: center;
	}
</style>
