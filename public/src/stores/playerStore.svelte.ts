import { getContext, setContext } from "svelte";

import { type PlayerState, emptyPlayerPresentation } from "@/components/player/types";
import { readPlaybackMethodPreference } from "@/core/player/playbackMethodPreference";
import type { PlaybackMethodPreference } from "@/core/player/playbackMethodPreference";
import type { PlayerPresentation, PlayerSnapshot, PlayerStationEvent } from "@/core/player/types";

const PLAYER_STORE_CONTEXT = Symbol("goradio-player-store");

/**
 * Initial identity values used when creating a player store.
 */
export interface PlayerStoreOptions {
	/** Station identifier used by the player. */
	stationId?: string;
	/** Initial station name used by the player. */
	stationName?: string;
}

/**
 * Reactive state shared by the default player component tree.
 */
export class PlayerStore {
	/** Current audible playback state. */
	playbackState = $state<PlayerState>("idle");

	/** Station identifier used by the player. */
	stationId = $state("");

	/** Initial or resolved station name. */
	stationName = $state("");

	/** Authoritative goradio server version. */
	serverVersion = $state("");

	/** Presentation snapshot published by the playback session. */
	presentation = $state<PlayerPresentation>(emptyPlayerPresentation());

	/** Latest station now-playing snapshot, including the queue and skip tally. */
	playing = $state<PlayerSnapshot | null>(null);

	/** Pushes a server snapshot into the playback session. */
	applySnapshot: ((snapshot: PlayerSnapshot) => void) | null = null;

	/** Keeps the displayed track position at 0:00. */
	holdPlayhead: (() => void) | null = null;

	/** Starts the displayed track position at 0:00 and lets it run. */
	resetPlayhead: (() => void) | null = null;

	/** Registers a callback for one station transition. */
	on: ((event: PlayerStationEvent, callback: (snapshot: PlayerSnapshot) => void) => () => void) | null = $state(null);

	/** Audio element owned by the playback runtime. */
	audio = $state<HTMLAudioElement | undefined>(undefined);

	/** Icecast routing preference; changing it rebinds the playback session. */
	playbackMethodPreference = $state<PlaybackMethodPreference>(readPlaybackMethodPreference());

	/**
	 * Creates a player store with the supplied station identity.
	 */
	constructor(options: PlayerStoreOptions = {}) {
		this.stationId = options.stationId ?? "";
		this.stationName = options.stationName ?? "";
	}

	/**
	 * Toggles playback on the bound audio element.
	 */
	toggle(): void {
		if (!this.audio) {
			return;
		}
		if (!this.audio.paused) {
			this.audio.pause();
			return;
		}
		this.playbackState = "buffering";
		void this.audio.play();
	}

	/**
	 * Resets values owned by the playback session.
	 */
	resetSession(): void {
		this.playbackState = "idle";
		this.presentation = emptyPlayerPresentation();
		this.playing = null;
		this.applySnapshot = null;
		this.holdPlayhead = null;
		this.resetPlayhead = null;
		this.on = null;
	}
}

/**
 * Creates and provides a player store to the current component tree.
 */
export function createPlayerStore(options: PlayerStoreOptions = {}): PlayerStore {
	const store = new PlayerStore(options);
	setContext(PLAYER_STORE_CONTEXT, store);
	return store;
}

/**
 * Retrieves the player store provided by the nearest player root.
 */
export function getPlayerStore(): PlayerStore {
	const store = getContext<PlayerStore>(PLAYER_STORE_CONTEXT);
	if (!store) {
		throw new Error("Player components must be rendered inside Player.svelte");
	}
	return store;
}
