<script lang="ts">
	import { onMount } from "svelte";

	import Artwork from "@/components/player/Artwork.svelte";
	import Controls from "@/components/player/Controls.svelte";
	import Metadata from "@/components/player/Metadata.svelte";
	import NowPlaying from "@/components/player/NowPlaying.svelte";
	import Progress from "@/components/player/Progress.svelte";
	import { initGoradioPlayer } from "@/core/player/session";
	import type { PlayerOptions, PlayerPlaybackState, PlayerSession } from "@/core/player/types";
	import { createPlayerStore } from "@/stores/playerStore.svelte";

	let {
		endpoint = "",
		stationId = "",
		stationName = "",
	}: {
		endpoint?: string;
		stationId?: string;
		stationName?: string;
	} = $props();

	/** Reactive state shared by the player component tree. */
	const playerStore = createPlayerStore();

	/** Keeps prop-based station identity synchronized with the shared store. */
	$effect(() => {
		playerStore.stationId = stationId;
		playerStore.stationName = stationName;
	});

	/** Document title using the station name and server version. */
	const documentTitle = $derived(
		`Station "${playerStore.stationName || playerStore.stationId || "goradio"}" | goradio${
			playerStore.serverVersion ? ` ${playerStore.serverVersion}` : ""
		}`,
	);

	/** Apply the title without svelte:head, so leaving the player cannot restore it over the next page. */
	$effect(() => {
		document.title = documentTitle;
	});

	/** Initialize once the audio element is bound; presentation arrives via callback. */
	onMount(() => {
		let cancelled = false;

		void fetch("/version", { cache: "no-store" })
			.then((response) => (response.ok ? response.json() : null))
			.then((body: { version?: string } | null) => {
				if (!cancelled && body?.version) {
					playerStore.serverVersion = body.version;
				}
			})
			.catch(() => {});

		return () => {
			cancelled = true;
		};
	});

	/** Bind the headless session to the audio element without sharing presentation DOM. */
	$effect(() => {
		const audioElement = playerStore.audio;
		const listenURL = endpoint;
		const playbackMethodPreference = playerStore.playbackMethodPreference;
		if (!audioElement || !listenURL) {
			return;
		}

		const playerOptions: PlayerOptions = {
			endpoint: listenURL,
			audioElement,
			playbackMethodPreference,
			onPlaybackStateChange: (state: PlayerPlaybackState) => {
				playerStore.playbackState = state;
			},
			onUpdate: ({ stationName: nextStationName, playing }) => {
				if (nextStationName) {
					playerStore.stationName = nextStationName;
				}
				playerStore.playing = playing;
			},
			onSnapshot: (snapshot) => {
				playerStore.playing = snapshot;
			},
			onPresentation: (next) => {
				playerStore.presentation = next;
			},
		};
		const player: PlayerSession = initGoradioPlayer(playerOptions);
		playerStore.applySnapshot = (snapshot) => player.applySnapshot(snapshot);
		playerStore.holdPlayhead = () => player.holdPlayhead();
		playerStore.resetPlayhead = () => player.resetPlayhead();
		playerStore.on = (event, callback) => player.on(event, callback);
		player.start();

		return () => {
			playerStore.applySnapshot = null;
			playerStore.holdPlayhead = null;
			playerStore.resetPlayhead = null;
			playerStore.on = null;
			player.destroy();
			playerStore.resetSession();
		};
	});
</script>

<!-- The component tree renders the snapshot; the session never writes these nodes. -->
<section
	class="player"
	data-endpoint={endpoint}
	aria-label={`${playerStore.stationName || playerStore.stationId || "goradio"} player`}
>
	<div class="cover-wrapper">
		<Artwork />
		<Controls />
	</div>
	<audio bind:this={playerStore.audio} controls class="audio-player"></audio>
	<Progress />
	<NowPlaying />
	<Metadata />
</section>

<style>
	:global(html),
	:global(body) {
		min-height: 100%;
		background: var(--player-bg);
		color: var(--player-text);
		font-family: "Noto Sans", "Noto Sans Arabic", "Noto Sans JP", sans-serif;
	}

	:global(body) {
		display: grid;
		place-items: center;
		min-height: 100vh;
		min-width: 0;
		width: 100%;
		max-width: none;
		margin: 0 auto;
		padding: 0;
	}

	:global(*),
	:global(*::before),
	:global(*::after) {
		box-sizing: border-box;
	}

	:global(goradio-player) {
		display: block;
		min-width: 0;
		width: 100%;
		max-width: 36rem;
	}

	:global(#app) {
		display: flex;
		justify-content: center;
		min-width: 0;
		width: 100%;
	}

	.audio-player {
		display: none;
	}

	.player {
		min-width: 0;
		width: min(100%, 36rem);
		max-width: 100%;
		margin: 0 auto;
		padding: 2rem 1.25rem 3rem;
		border-radius: 1.5rem;
		background: var(--player-panel);
		overflow: hidden;
	}

	.cover-wrapper {
		position: relative;
		width: min(100%, 22rem);
		aspect-ratio: 1;
		margin: 0 auto 1.5rem;
	}
</style>
