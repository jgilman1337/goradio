import { initGoradioPlayer } from "./session.js";

/**
 * Public entry point for the Goradio listener player.
 *
 * Custom HTML should import GoradioPlayer and construct one instance with an
 * elements map. The player never queries IDs, class names, or document-global
 * markup, so callers can use any HTML and CSS they choose. Only `audio` and
 * `endpoint` are required; all other presentation elements are optional.
 */
export class GoradioPlayer {
	constructor(options = {}) {
		// Initialize the player only after the module has loaded completely.
		this.options = options;
		this.session = initGoradioPlayer(options);
	}

	/** Returns the station ID derived from the configured stream URL. */
	get stationID() {
		return this.session.stationID;
	}

	/** Returns the latest station manifest snapshot. */
	get manifest() {
		return this.session.manifest;
	}

	/** Returns the latest `/playing` snapshot. */
	get playing() {
		return this.session.playing;
	}

	/** Refetches the station manifest and `/playing` snapshot. */
	refetch() {
		return this.session.refetch();
	}
}

/**
 * Initializes a player session for callers that prefer a function API.
 */
export { initGoradioPlayer };
