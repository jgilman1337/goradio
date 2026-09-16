/**
 * Track metadata exposed by a player adapter.
 */
export interface PlayerTrack {
	title?: string;
	artist?: string;
}

/**
 * Visible playback lifecycle state.
 */
export type PlayerState = "idle" | "buffering" | "playing" | "paused";

/**
 * DOM elements optionally updated by the Icecast playback session.
 */
export type PlayerElements = Record<string, Element | null | undefined>;
