<script lang="ts">
	import { onMount } from "svelte";

	import Artwork from "@/components/player/Artwork.svelte";
	import Controls from "@/components/player/Controls.svelte";
	import Metadata from "@/components/player/Metadata.svelte";
	import NowPlaying from "@/components/player/NowPlaying.svelte";
	import Progress from "@/components/player/Progress.svelte";
	import { type PlayerState, emptyPlayerPresentation } from "@/components/player/types";
	import { initGoradioPlayer } from "@/core/player/session";
	import type { PlayerOptions, PlayerPlaybackState, PlayerSession } from "@/core/player/types";

	let {
		endpoint = "",
		stationId = "",
		stationName = "",
	}: {
		endpoint?: string;
		stationId?: string;
		stationName?: string;
	} = $props();

	/** Local playback state used by the Svelte control. */
	let playbackState = $state<PlayerState>("idle");

	/** Station name shown in the document title after /info loads. */
	let resolvedStationName = $state("");

	/** Authoritative goradio server version from GET /version. */
	let serverVersion = $state("");

	/** Presentation snapshot published by the playback session. */
	let presentation = $state(emptyPlayerPresentation());

	/** Document title using the station name and server version. */
	const documentTitle = $derived(
		`Station "${resolvedStationName || stationName || stationId || "goradio"}" | goradio${
			serverVersion ? ` ${serverVersion}` : ""
		}`,
	);

	/** Audio element owned by the Icecast runtime. */
	let audio = $state<HTMLAudioElement | undefined>(undefined);

	/** Toggles playback on the bound audio element. */
	const toggle = () => {
		if (!audio) {
			return;
		}
		if (!audio.paused) {
			audio.pause();
			return;
		}
		playbackState = "buffering";
		void audio.play();
	};

	/** Initialize once the audio element is bound; presentation arrives via callback. */
	onMount(() => {
		let cancelled = false;

		void fetch("/version", { cache: "no-store" })
			.then((response) => (response.ok ? response.json() : null))
			.then((body: { version?: string } | null) => {
				if (!cancelled && body?.version) {
					serverVersion = body.version;
				}
			})
			.catch(() => {});

		return () => {
			cancelled = true;
		};
	});

	/** Bind the headless session to the audio element without sharing presentation DOM. */
	$effect(() => {
		const audioElement = audio;
		const listenURL = endpoint;
		if (!audioElement || !listenURL) {
			return;
		}

		const playerOptions: PlayerOptions = {
			endpoint: listenURL,
			audioElement,
			onPlaybackStateChange: (state: PlayerPlaybackState) => {
				playbackState = state;
			},
			onUpdate: ({ stationName: nextStationName }: { stationName?: string }) => {
				if (nextStationName) {
					resolvedStationName = nextStationName;
				}
			},
			onPresentation: (next) => {
				presentation = next;
			},
		};
		const player: PlayerSession = initGoradioPlayer(playerOptions);
		player.start();

		return () => {
			player.destroy();
			playbackState = "idle";
			presentation = emptyPlayerPresentation();
		};
	});
</script>

<svelte:head>
	<title>{documentTitle}</title>
</svelte:head>

<!-- The component tree renders the snapshot; the session never writes these nodes. -->
<section
	class="player"
	data-endpoint={endpoint}
	aria-label={`${resolvedStationName || stationName || stationId || "goradio"} player`}
>
	<div class="cover-wrapper">
		<Artwork
			alt={`${resolvedStationName || stationName || stationId || "goradio"} artwork`}
			src={presentation.artworkSrc}
			hidden={presentation.artworkHidden}
			buffering={presentation.buffering}
		/>
		<Controls state={playbackState} onToggle={toggle} />
	</div>
	<audio bind:this={audio} controls class="audio-player"></audio>
	<Progress elapsed={presentation.elapsed} duration={presentation.duration} ratio={presentation.progressRatio} />
	<NowPlaying
		stationId={stationId}
		title={presentation.title}
		byline={presentation.byline}
	/>
	<Metadata
		listeningTime={presentation.listeningTime}
		lag={presentation.lag}
		buffer={presentation.buffer}
		lagDebug={presentation.lagDebug}
		metadataText={presentation.metadataText}
		streamMetadata={presentation.streamMetadata}
		queue={presentation.queue}
		extraQueueCount={presentation.extraQueueCount}
	/>
</section>

<style>
	:global(:root) {
		--player-bg: #121212;
		--player-panel: #1c1c1c;
		--player-text: #f3f3f3;
		--player-muted: #9a9a9a;
		--player-accent: #3d9cfd;
		--player-track: #3a3a3a;
	}

	:global(html),
	:global(body) {
		min-height: 100%;
		background: var(--player-bg);
		color: var(--player-text);
		font-family: system-ui, sans-serif;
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
