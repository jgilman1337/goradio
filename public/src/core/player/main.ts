import type { PlaybackMethodPreference } from "./playbackMethodPreference";
import {
	readPlaybackMethodPreference,
	writePlaybackMethodPreference,
} from "./playbackMethodPreference";
import { initGoradioPlayer } from "./session";
import type {
	PlayerOptions,
	PlayerPlaybackState,
	PlayerPresentation,
	PlayerSession,
	PlayerSnapshot,
	PlayerStationEvent,
	PlayerUpdate,
} from "./types";

/** Options accepted by the public Goradio player wrapper. */
export type { PlayerOptions, PlayerPlaybackState, PlayerPresentation, PlayerSession };

/** Listener playback routing preference for custom player shells. */
export type { PlaybackMethodPreference };

/** Station data emitted by the public Goradio player wrapper. */
export type { PlayerUpdate as GoradioPlayerUpdate };

/**
 * Public player instance API implemented by {@link GoradioPlayer}.
 */
export interface GoradioPlayerInstance {
	/** Options used to initialize the player session. */
	readonly options: PlayerOptions;

	/** Stateful playback session owned by this public wrapper. */
	readonly session: PlayerSession;

	/** Returns the station ID derived from the configured stream URL. */
	readonly stationID: string | null;

	/** Returns the latest station manifest snapshot. */
	readonly manifest: unknown;

	/** Returns the latest `/playing` snapshot. */
	readonly playing: unknown;

	/** Refetches the station manifest and `/playing` snapshot. */
	refetch(): ReturnType<PlayerSession["refetch"]>;

	/** Applies a now-playing snapshot to the queue and the current song immediately. */
	applySnapshot(snapshot: PlayerSnapshot): void;

	/** Keeps the displayed track position at 0:00. */
	holdPlayhead(): void;

	/** Starts the displayed track position at 0:00 and lets it run. */
	resetPlayhead(): void;

	/**
	 * Registers a callback for one station transition.
	 * The snapshot is already applied. The returned function removes the callback.
	 */
	on(event: PlayerStationEvent, callback: (snapshot: PlayerSnapshot) => void): () => void;

	/** Binds presentation elements and begins stream playback. */
	start(): void;

	/** Releases the underlying stream session and browser event bindings. */
	destroy(): void;
}

/**
 * Public entry point for the Goradio listener player.
 *
 * Custom HTML should import GoradioPlayer and construct one instance with an
 * elements map. The player never queries IDs, class names, or document-global
 * markup, so callers can use any HTML and CSS they choose. Only `audio` and
 * `endpoint` are required; all other presentation elements are optional.
 */
export class GoradioPlayer implements GoradioPlayerInstance {
	/** Options used to initialize the player session. */
	readonly options: PlayerOptions;

	/** Stateful playback session owned by this public wrapper. */
	readonly session: PlayerSession;

	/**
	 * Creates a Goradio player backed by the Icecast metadata runtime.
	 *
	 * @param options - Stream endpoint, DOM bindings, and update callback.
	 */
	constructor(options: PlayerOptions = {}) {
		// Initialize the player only after the module has loaded completely.
		this.options = options;
		this.session = initGoradioPlayer(options);
	}

	/** Returns the station ID derived from the configured stream URL. */
	get stationID(): string | null {
		return this.session.stationID;
	}

	/** Returns the latest station manifest snapshot. */
	get manifest(): unknown {
		return this.session.manifest;
	}

	/** Returns the latest `/playing` snapshot. */
	get playing(): unknown {
		return this.session.playing;
	}

	/** Refetches the station manifest and `/playing` snapshot. */
	refetch(): ReturnType<PlayerSession["refetch"]> {
		return this.session.refetch();
	}

	/** Applies a now-playing snapshot to the queue and the current song immediately. */
	applySnapshot(snapshot: PlayerSnapshot): void {
		this.session.applySnapshot(snapshot);
	}

	/** Keeps the displayed track position at 0:00. */
	holdPlayhead(): void {
		this.session.holdPlayhead();
	}

	/** Starts the displayed track position at 0:00 and lets it run. */
	resetPlayhead(): void {
		this.session.resetPlayhead();
	}

	/**
	 * Registers a callback for one station transition.
	 * The snapshot is already applied. The returned function removes the callback.
	 */
	on(event: PlayerStationEvent, callback: (snapshot: PlayerSnapshot) => void): () => void {
		return this.session.on(event, callback);
	}

	/** Binds presentation elements and begins stream playback. */
	start(): void {
		this.session.start();
	}

	/** Releases the underlying stream session and browser event bindings. */
	destroy(): void {
		this.session.destroy();
	}
}

/**
 * Initializes a player session for callers that prefer a function API.
 */
export {
	initGoradioPlayer,
	readPlaybackMethodPreference,
	writePlaybackMethodPreference,
};
