/**
 * Types shared by the headless player runtime and its presentation layers.
 */

import type { PlaybackMethodPreference } from "@/core/player/playbackMethodPreference";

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
 * Metadata values emitted by an Icecast or station API source.
 */
export type PlayerMetadata = Record<string, unknown>;

/**
 * Minimal audio buffer surface used by timing helpers.
 */
export interface PlayerAudioLike {
	/** Buffered time ranges. */
	buffered: TimeRanges;

	/** Current playback position in seconds. */
	currentTime: number;
}

/**
 * Codec-specific stream settings.
 */
export interface PlayerStreamProfile {
	/** Whether the stream uses Ogg/Opus timing. */
	isOgg: boolean;

	/** Whether startup playback should be held until buffered. */
	needsStartupHold: boolean;

	/** Options passed to the metadata player. */
	playerOptions: Record<string, unknown>;
}

/**
 * Session state returned by stream resolution.
 */
export interface PlayerStreamSession {
	/** Current station snapshot, if available. */
	snapshot: PlayerSnapshot | null;

	/** Codec-specific playback settings. */
	profile: PlayerStreamProfile;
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

	/** Why this websocket snapshot was pushed. Empty on hydration frames. */
	event?: string;

	/** Listeners who have voted to skip the current song. */
	vote_skips?: number;

	/** Votes required before the song skips. */
	vote_skips_required?: number;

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
 * Phase of a song-change notification.
 */
export type PlayerSongChangePhase = "before" | "after";

/**
 * Event delivered to song-change callbacks and hooks.
 */
export interface PlayerSongChangeEvent {
	/** Whether the event occurs before or after the song boundary. */
	phase: PlayerSongChangePhase;

	/** Stable key for the song at the boundary. */
	songKey: string;

	/** Stable key for the previously heard song, when known. */
	previousSongKey: string;

	/** Metadata for the song associated with the event. */
	metadata: PlayerMetadata;
}

/**
 * Callback invoked for a song-change phase.
 */
export type PlayerSongChangeCallback = (event: PlayerSongChangeEvent) => void;

/**
 * One callback registration in the song-change event registry.
 */
export interface PlayerSongChangeRegistration {
	/** Delay in milliseconds relative to the event phase. */
	delayMS: number;

	/** Function invoked when the registration reaches its delay. */
	callback: PlayerSongChangeCallback;
}

/**
 * DOM bindings and configuration accepted by the playback session.
 */
export interface PlayerOptions {
	/** Stream URL or endpoint input element. */
	endpoint?: string | HTMLInputElement;

	/** Optional DOM elements updated by the session. */
	elements?: Record<string, unknown>;

	/** Direct audio element used for playback. */
	audioElement?: HTMLAudioElement;

	/** Legacy endpoint input element option. */
	endpointElement?: HTMLInputElement;

	/** Called when station data is refreshed. */
	onUpdate?: (update: PlayerUpdate) => void;

	/** Called with each now-playing snapshot, including vote tallies and song changes. */
	onSnapshot?: (snapshot: PlayerSnapshot) => void;

	/** Called when presentation state changes, independent of the DOM. */
	onPresentation?: (presentation: PlayerPresentation) => void;

	/** Called when the initial live buffer has finished filling. */
	onPlaybackReady?: () => void;

	/** Called when audible playback state changes. */
	onPlaybackStateChange?: (state: PlayerPlaybackState) => void;

	/** Seconds of audio to buffer before starting playback. */
	startupBufferSeconds?: number;

	/** Maximum time to wait for the startup buffer before forcing playback. */
	startupBufferTimeoutSeconds?: number;

	/**
	 * Icecast playback routing. When omitted, the value in localStorage is used,
	 * then the codec default (MediaSource for MP3/AAC, html5 for Opus).
	 */
	playbackMethodPreference?: PlaybackMethodPreference;
}

/**
 * Upcoming song shown in the listener queue strip.
 */
export interface PlayerQueueItem {
	/** Display title for the queued song. */
	title: string;

	/** Artwork URL for the queued song, when available. */
	artworkSrc: string;
}

/**
 * One buffered-ahead metadata row for diagnostics.
 */
export interface PlayerStreamMetadataRow {
	/** Stream clock when the metadata becomes audible. */
	time: string;

	/** Formatted metadata payload. */
	metadata: string;
}

/**
 * Snapshot of everything a presentation layer should render.
 *
 * The session owns this data. UI must not treat the DOM as the source of truth.
 */
export interface PlayerPresentation {
	/** Current title, including transitional copy such as Connecting…. */
	title: string;

	/** Current byline, including buffering status. */
	byline: string;

	/** Object URL or data URL for cover art. */
	artworkSrc: string;

	/** Whether cover art should stay hidden. */
	artworkHidden: boolean;

	/** Whether the cover should show the startup-buffer treatment. */
	buffering: boolean;

	/** Elapsed time label. */
	elapsed: string;

	/** Duration label. */
	duration: string;

	/** Heard position as a 0–1 fill ratio. */
	progressRatio: number;

	/** Total listening clock. */
	listeningTime: string;

	/** Boundary lag label. */
	lag: string;

	/** Buffered audio label. */
	buffer: string;

	/** Diagnostic live-edge line. */
	lagDebug: string;

	/** Formatted current metadata block. */
	metadataText: string;

	/** Buffered-ahead metadata rows. */
	streamMetadata: PlayerStreamMetadataRow[];

	/** Upcoming songs shown in the queue. */
	queue: PlayerQueueItem[];

	/** Songs omitted from the queue strip. */
	extraQueueCount: number;
}

/**
 * Station data published after a manifest or now-playing refresh.
 */
export interface PlayerUpdate {
	/** Latest station manifest response. */
	manifest: unknown;

	/** Latest station playing response. */
	playing: PlayerSnapshot | null;

	/** Station identifier derived from the listen endpoint. */
	stationID: string | null;

	/** Station display name from the manifest, when present. */
	stationName?: string;
}

/**
 * Station transitions a custom player can subscribe to.
 * The session applies the snapshot before calling the hook.
 */
export const playerStationEvents = [
	"playback_start",
	"playback_stop",
	"pause",
	"unpause",
	"song_eof",
	"song_skip",
	"song_idle_skip",
	"song_unplayable",
	"queue_update",
	"vote_update",
] as const;

/** One named station transition delivered by the player SDK. */
export type PlayerStationEvent = (typeof playerStationEvents)[number];

/**
 * Reports whether a websocket snapshot field is a station hook name.
 */
export function isPlayerStationEvent(value: unknown): value is PlayerStationEvent {
	return typeof value === "string" && (playerStationEvents as readonly string[]).includes(value);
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

	/** Applies a now-playing snapshot to the queue and the current song immediately. */
	applySnapshot: (snapshot: PlayerSnapshot) => void;

	/** Keeps the displayed track position at 0:00. */
	holdPlayhead: () => void;

	/** Starts the displayed track position at 0:00 and lets it run. */
	resetPlayhead: () => void;

	/** Registers a callback before each song boundary. */
	onBeforeSongChange: (callback: PlayerSongChangeCallback, delayMS?: number) => () => void;

	/** Registers a callback at each song change. */
	onSongChange: (callback: PlayerSongChangeCallback, delayMS?: number) => () => void;

	/** Registers a callback after each song change. */
	onAfterSongChange: (callback: PlayerSongChangeCallback, delayMS?: number) => () => void;

	/**
	 * Registers a callback for one station transition.
	 * The snapshot is already applied. The returned function removes the callback.
	 */
	on: (event: PlayerStationEvent, callback: (snapshot: PlayerSnapshot) => void) => () => void;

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
