/**
 * Immutable playback tuning values shared by the Goradio player session.
 *
 * Keeping these values outside the session implementation makes the runtime
 * policy visible without mixing it with mutable listener state.
 */

/** Extra tolerance for metadata boundaries scheduled by HTML5 Opus. */
export const OPUS_BOUNDARY_SLACK_MS = 80;

/** Seconds of decoded audio collected before playback starts. */
export const START_BUFFER_SECONDS = 3;

/** Startup buffer duration in milliseconds. */
export const START_BUFFER_MS = START_BUFFER_SECONDS * 1000;

/** Maximum startup-buffer wait before playback is forced. */
export const STARTUP_BUFFER_TIMEOUT_SECONDS = 12;

/** Target live buffer maintained for html5 playback. */
export const LIVE_BUFFER_TARGET_SECONDS = START_BUFFER_SECONDS;

/** Extra buffer tolerance before live-buffer trimming starts. */
export const LIVE_BUFFER_TRIM_HYSTERESIS_SECONDS = 0.25;

/** Preferred player buffer duration. */
export const PLAYER_BUFFER_SECONDS = START_BUFFER_SECONDS;

/** Initial reconnect delay in milliseconds. */
export const CONNECTION_RETRY_MIN_MS = 750;

/** Maximum reconnect delay in milliseconds. */
export const CONNECTION_RETRY_MAX_MS = 8000;

/** Time before rebuilding a player stuck waiting for the stream. */
export const LIBRARY_RETRY_REBUILD_MS = 12000;

/** Maximum number of upcoming songs rendered in the queue. */
export const MAX_QUEUE_SLOTS = 5;

/** Pause between queue marquee movements in milliseconds. */
export const QUEUE_MARQUEE_PAUSE_MS = 3000;

/** Approximate queue marquee speed in pixels per second. */
export const QUEUE_MARQUEE_SPEED_PX_PER_SECOND = 13.5;
