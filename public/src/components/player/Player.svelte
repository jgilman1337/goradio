<script lang="ts">
	import { onMount, tick } from "svelte";
	import { initGoradioPlayer } from "@/core/player/session";
	import type { PlayerOptions, PlayerPlaybackState, PlayerSession } from "@/core/player/types";
	import Artwork from "@/components/player/Artwork.svelte";
	import Controls from "@/components/player/Controls.svelte";
	import Metadata from "@/components/player/Metadata.svelte";
	import NowPlaying from "@/components/player/NowPlaying.svelte";
	import Progress from "@/components/player/Progress.svelte";
	import type { PlayerElements, PlayerState } from "@/components/player/types";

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

	/** Document title using the station name and server version. */
	const documentTitle = $derived(
		`Station "${resolvedStationName || stationName || stationId || "goradio"}" | goradio${
			serverVersion ? ` ${serverVersion}` : ""
		}`,
	);

	/** Audio element owned by the Icecast runtime. */
	let audio = $state<HTMLAudioElement | undefined>(undefined);

	/** DOM bindings shared by all Svelte player components. */
	const elements: PlayerElements = {};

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

	/** Waits until child components publish the DOM bindings the runtime needs. */
	const waitForBindings = async (): Promise<boolean> => {
		for (let attempt = 0; attempt < 20; attempt += 1) {
			await tick();
			if (elements.cover && elements.title && elements.playButton && elements.fill && audio) {
				return true;
			}
		}
		return Boolean(audio);
	};

	/** Initialize after child components publish their DOM bindings. */
	onMount(() => {
		let player: PlayerSession | null = null;
		let cancelled = false;

		void fetch("/version", { cache: "no-store" })
			.then((response) => (response.ok ? response.json() : null))
			.then((body: { version?: string } | null) => {
				if (!cancelled && body?.version) {
					serverVersion = body.version;
				}
			})
			.catch(() => {});

		void waitForBindings().then((ready) => {
			if (cancelled || !ready || !endpoint || !audio) {
				return;
			}

			elements.audio = audio;
			const playerOptions: PlayerOptions = {
				endpoint,
				elements,
				onPlaybackStateChange: (state: PlayerPlaybackState) => {
					playbackState = state;
				},
				onUpdate: ({ stationName: nextStationName }) => {
					if (nextStationName) {
						resolvedStationName = nextStationName;
					}
				},
			};
			player = initGoradioPlayer(playerOptions);
			player.start();
		});

		return () => {
			cancelled = true;
			player?.destroy();
			player = null;
			playbackState = "idle";
		};
	});
</script>

<svelte:head>
	<title>{documentTitle}</title>
</svelte:head>

<!-- The component tree provides the presentation while the core owns playback. -->
<section class="player" data-endpoint={endpoint} aria-label={`${resolvedStationName || stationName || stationId || "goradio"} player`}>
	<div class="cover-wrapper">
		<Artwork {elements} alt={`${resolvedStationName || stationName || stationId || "goradio"} artwork`} />
		<Controls {elements} state={playbackState} onToggle={toggle} />
	</div>
	<audio bind:this={audio} controls class="audio-player"></audio>
	<Progress {elements} />
	<NowPlaying {elements} />
	<Metadata {elements} />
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
		max-width: 36rem;
		margin: 0 auto;
		padding: 2rem 1.25rem 3rem;
	}

	:global(*),
	:global(*::before),
	:global(*::after) {
		box-sizing: border-box;
	}

	.audio-player {
		display: none;
	}

	.cover-wrapper {
		position: relative;
		width: min(100%, 22rem);
		aspect-ratio: 1;
		margin: 0 auto 1.5rem;
	}
</style>
