/**
 * Types shared by the headless player runtime and its presentation layers.
 */

/**
 * Artwork embedded in a station song.
 */
export interface PlayerArtwork {
	/** Base64-encoded image data. */
	data?: string;

	/** Image MIME type. */
	mime_type?: string;
}

/**
 * Current or queued station song.
 */
export interface PlayerSong {
	/** Song artist. */
	artist?: string;

	/** Song title. */
	title?: string;

	/** Song album. */
	album?: string;

	/** Optional source path or filename. */
	path?: string;
	filename?: string;

	/** Optional embedded artwork. */
	artwork?: PlayerArtwork;

	/** Additional API fields. */
	[key: string]: unknown;
}

/**
 * Now-playing response shape returned by the station API.
 */
export interface PlayerPlaying {
	/** Song currently being played. */
	current?: PlayerSong;
}

/**
 * Now-playing snapshot returned by the station API.
 */
export interface PlayerSnapshot {
	/** Current song. */
	current?: PlayerSong;

	/** Current stream position. */
	position?: number | string;

	/** Current song epoch. */
	song_epoch?: number | string;

	/** Current stream duration. */
	duration?: number | string;

	/** Upcoming songs. */
	queue?: { next?: PlayerSong[]; previous?: PlayerSong[] };

	/** Additional API fields. */
	[key: string]: unknown;
}

/**
 * Audible playback states reported by the runtime.
 */
export type PlayerPlaybackState = "buffering" | "playing" | "paused";

/**
 * DOM bindings and configuration accepted by the playback session.
 */
export interface PlayerOptions {
	/** Stream URL or endpoint input element. */
	endpoint?: string | HTMLInputElement;

	/** Optional DOM elements updated by the session. */
	elements?: Record<string, any>;

	/** Direct audio element used for playback. */
	audioElement?: HTMLAudioElement;

	/** Legacy endpoint input element option. */
	endpointElement?: HTMLInputElement;

	/** Called when station data is refreshed. */
	onUpdate?: (update: PlayerUpdate) => void;

	/** Called when the initial live buffer has finished filling. */
	onPlaybackReady?: () => void;

	/** Called when audible playback state changes. */
	onPlaybackStateChange?: (state: PlayerPlaybackState) => void;

	/** Seconds of audio to buffer before starting playback. */
	startupBufferSeconds?: number;

	/** Maximum time to wait for the startup buffer before forcing playback. */
	startupBufferTimeoutSeconds?: number;
}

/**
 * Station data published after a manifest or now-playing refresh.
 */
export interface PlayerUpdate {
	/** Latest station manifest response. */
	manifest: unknown;

	/** Latest station playing response. */
	playing: PlayerPlaying | null;

	/** Station identifier derived from the listen endpoint. */
	stationID: string | null;

	/** Station display name from the manifest, when present. */
	stationName?: string;
}

/**
 * Public operations exposed by an initialized playback session.
 */
export interface PlayerSession {
	/** Current station manifest. */
	readonly manifest: unknown;

	/** Current now-playing response. */
	readonly playing: PlayerPlaying | null;

	/** Current station identifier. */
	readonly stationID: string | null;

	/** Refreshes the station manifest and now-playing response. */
	refetch: () => Promise<PlayerUpdate>;

	/** Binds presentation elements and begins stream playback. */
	start: () => void;

	/** Releases timers, event listeners, and the active stream session. */
	destroy: () => void;
}

/**
 * Normalized server timing state used for live-edge calculations.
 */
export interface ServerSnapshot {
	/** Whether the station is currently playing. */
	playing: boolean;

	/** Position reported by the station in milliseconds. */
	positionMS: number;

	/** Server uptime reported by the station in milliseconds. */
	serverUptimeMS: number;

	/** Browser timestamp when the snapshot was received. */
	receivedAt: number;

	/** Current song epoch. */
	songEpoch: number | null;

	/** Stable current-song key. */
	songKey: string;
}
