<script lang="ts">
	import type { PlayerSnapshot } from "@/core/player/types";
	import { getPlayerStore } from "@/stores/playerStore.svelte";

	import DownloadBtn from "./DownloadBtn.svelte";

	/** Shared player state provided by the player root. */
	const playerStore = getPlayerStore();

	/** Epoch this browser has already voted on. */
	let votedEpoch = $state<number | null>(null);

	/** Stable id for this browser tab. One tab is one voter. */
	const voterID = (): string => {
		const key = "goradio-voter";
		try {
			const existing = sessionStorage.getItem(key);
			if (existing) {
				return existing;
			}
			const created = crypto.randomUUID();
			sessionStorage.setItem(key, created);
			return created;
		} catch {
			// sessionStorage can be blocked; this page then shares one voter id.
			return "goradio-voter";
		}
	};

	/** Votes recorded for the song currently on the station. */
	const votes = $derived(playerStore.playing?.vote_skips ?? 0);

	/** Votes required before the station skips. Two thirds of the listeners. */
	const required = $derived(playerStore.playing?.vote_skips_required || 1);

	/** Playhead epoch of the song the tally belongs to. */
	const songEpoch = $derived(Number(playerStore.playing?.song_epoch) || 0);

	/** This tab has already voted on the song now playing. */
	const voted = $derived(votedEpoch !== null && votedEpoch === songEpoch);

	/** True while a listener skip is being shown. */
	let skipping = $state(false);

	/** Identifies the current skipping period so an older timer cannot end it. */
	let skipGeneration = $state(0);

	/** Button label. A recorded vote stays disabled until the song changes. */
	const label = $derived(voted ? "vote recorded" : `Skip ${votes}/${required}`);

	/**
	 * A listener skip holds the bar at 0:00 while Loading... is on screen.
	 * Natural song changes do not.
	 */
	$effect(() => {
		const subscribe = playerStore.on;
		if (!subscribe) {
			return;
		}
		return subscribe("song_skip", () => {
			skipping = true;
			skipGeneration += 1;
			playerStore.holdPlayhead?.();
		});
	});

	/**
	 * Clears the skipping note after the new song has been on screen briefly.
	 * The playhead returns to the start once that note is gone.
	 */
	$effect(() => {
		if (!skipping) {
			return;
		}
		const generation = skipGeneration;
		const timer = window.setTimeout(() => {
			if (generation !== skipGeneration) {
				return;
			}
			skipping = false;
			playerStore.resetPlayhead?.();
		}, 2500);
		return () => window.clearTimeout(timer);
	});

	/**
	 * Casts this browser's vote. A skip updates the queue and now playing from the response.
	 */
	/** Downloads the song currently on the station. */
	const download = () => {
		const stationId = playerStore.stationId;
		if (!stationId) {
			return;
		}
		const downloadURL = new URL(`/stations/${encodeURIComponent(stationId)}/download`, window.location.origin);
		window.open(downloadURL, "_blank", "noopener,noreferrer");
	};

	const vote = () => {
		if (voted || skipping) {
			return;
		}
		const stationId = playerStore.stationId;
		if (!stationId) {
			return;
		}
		const epoch = songEpoch;
		votedEpoch = epoch;
		void fetch(`/stations/${encodeURIComponent(stationId)}/voteskip`, {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ voter: voterID() }),
		})
			.then((response) => (response.ok ? response.json() : null))
			.then((snapshot: PlayerSnapshot | null) => {
				if (!snapshot) {
					if (votedEpoch === epoch) {
						votedEpoch = null;
					}
					return;
				}
				playerStore.applySnapshot?.(snapshot);
			})
			.catch(() => {
				if (votedEpoch === epoch) {
					votedEpoch = null;
				}
			});
	};
</script>

<div class="skip-row">
	<DownloadBtn
		size="2.15rem"
		colorOuter="var(--player-track)"
		colorInner="var(--player-text)"
		colorOuterHover="var(--player-accent)"
		colorInnerHover="#111"
		disabled={!playerStore.stationId}
		onClick={download}
	/>
	<button
		class="skip"
		class:voted
		type="button"
		disabled={!playerStore.stationId || voted || skipping}
		onclick={vote}
		aria-label={label}
	>
		{#if voted}
			<svg class="skip-icon skip-icon-recorded" viewBox="0 0 24 24" aria-hidden="true" xmlns="http://www.w3.org/2000/svg">
				<circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-width="2" />
				<path
					d="M8.5 12.2 10.8 14.5 15.8 9.5"
					fill="none"
					stroke="currentColor"
					stroke-linecap="round"
					stroke-linejoin="round"
					stroke-width="2"
				/>
			</svg>
		{:else}
			<svg class="skip-icon" viewBox="0 0 24 24" aria-hidden="true" xmlns="http://www.w3.org/2000/svg">
				<path fill="currentColor" d="M6 18l8.5-6L6 6v12zm2-12v12l8.5-6L8 6z" />
				<path fill="currentColor" d="M16 6h2v12h-2V6z" />
			</svg>
		{/if}
		<span class="skip-label">{label}</span>
	</button>
	{#if skipping}
		<span class="skipping">Loading...</span>
	{/if}
</div>

<style>
	.skip-row {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		margin-top: 0.75rem;
	}

	.skipping {
		margin-left: auto;
		color: var(--player-muted);
		font-size: 0.9rem;
	}

	.skip {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
		border: 0;
		border-radius: 999px;
		padding: 0.4rem 0.9rem;
		background: var(--player-track);
		color: var(--player-text);
		font: inherit;
		font-size: 0.9rem;
		cursor: pointer;
	}

	.skip-icon {
		width: 1.1rem;
		height: 1.1rem;
		flex-shrink: 0;
	}

	.skip-icon-recorded {
		color: var(--player-muted);
		opacity: 0.85;
	}

	.skip-label {
		line-height: 1;
	}

	.skip:hover:not(:disabled) {
		background: var(--player-accent);
		color: #111;
	}

	.skip:disabled {
		cursor: default;
		opacity: 0.7;
	}

	.skip.voted,
	.skip.voted:disabled {
		background: var(--player-track);
		color: var(--player-muted);
		cursor: not-allowed;
		opacity: 1;
	}
</style>
