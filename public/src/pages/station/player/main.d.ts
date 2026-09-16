/**
 * DOM and URL options accepted by the legacy Goradio player API.
 */
export interface GoradioPlayerOptions {
	endpoint?: string;
	elements?: Record<string, Element | null>;
	onUpdate?: (update: GoradioPlayerUpdate) => void;
}

/**
 * Station data published after manifest or now-playing refreshes.
 */
export interface GoradioPlayerUpdate {
	playing?: {
		current?: {
			artist?: string;
			title?: string;
			artwork?: {
				data?: string;
				mime_type?: string;
			};
		};
	};
}

/**
 * Public Icecast-backed player API.
 */
export class GoradioPlayer {
	/**
	 * Creates a player session for the supplied stream endpoint.
	 */
	constructor(options?: GoradioPlayerOptions);

	/**
	 * Returns the current station identifier.
	 */
	readonly stationID: string | null;

	/**
	 * Returns the latest station manifest.
	 */
	readonly manifest: unknown;

	/**
	 * Returns the latest now-playing snapshot.
	 */
	readonly playing: unknown;

	/**
	 * Refreshes station and now-playing data.
	 */
	refetch(): Promise<unknown>;
}

/**
 * Initializes the lower-level Goradio player session.
 */
export function initGoradioPlayer(
	options?: GoradioPlayerOptions,
): Record<string, unknown>;
