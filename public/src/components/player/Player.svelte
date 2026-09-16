<script lang="ts">
	import { onMount, tick } from "svelte";
	import { GoradioPlayer, type GoradioPlayerUpdate } from "@/core/player/main";
	import Artwork from "@/components/player/Artwork.svelte";
	import Controls from "@/components/player/Controls.svelte";
	import Metadata from "@/components/player/Metadata.svelte";
	import NowPlaying from "@/components/player/NowPlaying.svelte";
	import Progress from "@/components/player/Progress.svelte";
	import type { PlayerElements, PlayerTrack } from "@/components/player/types";

	/** Stream endpoint consumed by the Icecast runtime. */
	export let endpoint: string = "";

	/** Station name used for accessible labels and the document title. */
	export let stationName: string = "Goradio";

	/** Local playback state used by the Svelte control. */
	let state: string = "idle";

	/** Current track displayed by the Svelte identity component. */
	let track: PlayerTrack | null = null;

	/** Current playback position used by the fallback progress renderer. */
	let position: number = 0;

	/** Current track duration used by the fallback progress renderer. */
	let duration: number = 0;

	/** Current artwork object URL. */
	let artwork: string = "";

	/** Previous artwork URL that must be revoked during replacement. */
	let artworkURL = "";

	/** Audio element owned by the Icecast runtime. */
	let audio: HTMLAudioElement;

	/** Active Icecast player session. */
	let icecastPlayer: GoradioPlayer | null = null;

	/** DOM bindings shared by all Svelte player components. */
	const elements: PlayerElements = {};

	/** Toggles playback on the bound audio element. */
	const toggle = () => {
		if (!audio) {
			return;
		}
		if (!audio.paused) {
			audio.pause();
			state = "paused";
			return;
		}
		state = "playing";
		void audio.play();
	};

	/** Initialize the Icecast runtime after all child DOM bindings exist. */
	onMount(() => {
		void tick().then(() => {
			if (endpoint && audio) {
				icecastPlayer = new GoradioPlayer({
					endpoint,
					elements: {
						...elements,
						audio,
					},
					/** Apply refreshed station data to Svelte-owned state. */
					onUpdate: ({ playing }: GoradioPlayerUpdate) => {
						const current = playing?.current;
						const artworkData = current?.artwork?.data;

						if (current) {
							track = {
								artist: current.artist,
								title: current.title,
							};
						}
						if (!artworkData) {
							return;
						}

						const binary = atob(artworkData);
						const bytes = Uint8Array.from(binary, (character) => character.charCodeAt(0));
						if (artworkURL) {
							URL.revokeObjectURL(artworkURL);
						}
						artworkURL = URL.createObjectURL(
							new Blob([bytes], {
								type: current?.artwork?.mime_type ?? "image/jpeg",
							}),
						);
						artwork = artworkURL;
					},
				});
			}
		});

		return () => {
			if (artworkURL) {
				URL.revokeObjectURL(artworkURL);
			}
		};
	});
</script>

<svelte:head>
	<title>{stationName} player</title>
</svelte:head>

<!-- The component tree provides the presentation while the core owns playback. -->
<section class="player" data-endpoint={endpoint} aria-label={`${stationName} player`}>
	<div class="cover-wrapper">
		<Artwork {elements} src={artwork} alt={`${stationName} artwork`} />
		<Controls {elements} {state} onToggle={toggle} />
	</div>
	<audio
		bind:this={audio}
		controls
		class="audio-player"
		on:pause={() => (state = "paused")}
		on:play={() => (state = "playing")}
	></audio>
	<Progress {elements} {position} {duration} />
	<NowPlaying {elements} {track} />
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
