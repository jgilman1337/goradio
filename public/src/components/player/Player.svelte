<script lang="ts">
	import { onMount, tick } from "svelte";
	import {
		GoradioPlayer,
		type GoradioPlayerUpdate,
	} from "@/pages/station/player/main.js";
	import Artwork from "@/components/player/Artwork.svelte";
	import Controls from "@/components/player/Controls.svelte";
	import Metadata from "@/components/player/Metadata.svelte";
	import NowPlaying from "@/components/player/NowPlaying.svelte";
	import Progress from "@/components/player/Progress.svelte";
	import type {
		PlayerAdapter,
		PlayerElements,
		PlayerSnapshot,
		PlayerTrack,
	} from "@/components/player/types";

	export let adapter: PlayerAdapter | null = null;
	export let endpoint: string = "";
	export let stationName: string = "Goradio";

	let state: string = "idle";
	let track: PlayerTrack | null = null;
	let position: number = 0;
	let duration: number = 0;
	let artwork: string = "";
	let artworkURL = "";
	let audio: HTMLAudioElement;
	let icecastPlayer: GoradioPlayer | null = null;
	const elements: PlayerElements = {};

	const toggle = () => {
		if (!audio) {
			return;
		}
		if (!audio.paused) {
			audio.pause();
			state = "paused";
			adapter?.pause?.();
			return;
		}
		state = "playing";
		void (adapter?.play?.() ?? audio.play());
	};

	onMount(() => {
		let unsubscribe: void | (() => void);

		void tick().then(() => {
			if (!adapter && endpoint && audio) {
				icecastPlayer = new GoradioPlayer({
					endpoint,
					elements: {
						...elements,
						audio,
					},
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
						const bytes = Uint8Array.from(binary, (character) =>
							character.charCodeAt(0),
						);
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

			unsubscribe = adapter?.subscribe?.((snapshot: PlayerSnapshot) => {
				state = snapshot.state ?? state;
				track = snapshot.track ?? track;
				position = snapshot.position ?? position;
				duration = snapshot.duration ?? duration;
				artwork = snapshot.artwork ?? artwork;
			});
		});

		return () => {
			unsubscribe?.();
			if (artworkURL) {
				URL.revokeObjectURL(artworkURL);
			}
		};
	});
</script>

<svelte:head>
	<title>{stationName} player</title>
</svelte:head>

<section class="player" data-endpoint={endpoint} aria-label={`${stationName} player`}>
	<Artwork {elements} src={artwork} alt={`${stationName} artwork`} />
	<Controls {elements} {state} onToggle={toggle} />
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
