/**
 * Track metadata exposed by a player adapter.
 */
export interface PlayerTrack {
	title?: string;
	artist?: string;
}

/**
 * Current state published by a player adapter.
 */
export interface PlayerSnapshot {
	state?: string;
	track?: PlayerTrack | null;
	position?: number;
	duration?: number;
	artwork?: string;
}

/**
 * Headless player API consumed by the Svelte components.
 */
export interface PlayerAdapter {
	play?: () => void | Promise<void>;
	pause?: () => void;
	subscribe?: (
		listener: (snapshot: PlayerSnapshot) => void,
	) => void | (() => void);
}

/**
 * DOM elements optionally updated by the Icecast playback session.
 */
export type PlayerElements = Record<string, Element | null | undefined>;
