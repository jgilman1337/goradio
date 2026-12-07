/**
 * Browser event wiring for the Goradio player.
 *
 * Event handlers remain supplied by the session module so this file only
 * connects caller-provided elements. No element IDs, class names, or markup
 * structure are required here.
 */

/**
 * Binds player events and returns a function that removes every binding.
 *
 * @param {object} handlers - Elements and callbacks for one player session.
 * @returns {() => void} Removes the installed event listeners.
 */
export interface PlayerEventHandlers {
	/** Audio output element. */
	audio: HTMLAudioElement;

	/** Optional cover click target. */
	cover: Element;

	/** Endpoint input element. */
	endpoint: HTMLInputElement;

	/** Called when playback reaches the end. */
	onEnded: EventListener;

	/** Called when the endpoint changes. */
	onEndpointChange: EventListener;

	/** Called when audio data loads. */
	onLoadedData: EventListener;

	/** Called when playback pauses. */
	onPause: EventListener;

	/** Called when playback is requested. */
	onPlay: EventListener;

	/** Called when playback starts. */
	onPlaying: EventListener;

	/** Called when the audio buffer advances. */
	onProgress: EventListener;

	/** Called while audio is waiting. */
	onWaiting: EventListener;

	/** Called when the cover is clicked. */
	onCoverClick: EventListener;
}

/**
 * Binds the session event handlers to their DOM elements.
 */
export function bindPlayerEvents(handlers: PlayerEventHandlers): () => void {
	const {
		audio,
		cover,
		endpoint,
		onEnded,
		onEndpointChange,
		onLoadedData,
		onPause,
		onPlay,
		onPlaying,
		onProgress,
		onWaiting,
		onCoverClick,
	} = handlers;
	const bindings: Array<[Element, string, EventListener]> = [
		[cover, "click", onCoverClick],
		[audio, "play", onPlay],
		[audio, "playing", onPlaying],
		[audio, "progress", onProgress],
		[audio, "loadeddata", onLoadedData],
		[audio, "waiting", onWaiting],
		[audio, "pause", onPause],
		[audio, "ended", onEnded],
		[endpoint, "change", onEndpointChange],
	];

	// Install each caller-provided callback on its corresponding element.
	for (const [element, event, callback] of bindings) {
		element.addEventListener(event, callback);
	}

	// Return one cleanup operation for callers that replace or destroy a
	// player session.
	return () => {
		// Remove each previously installed callback from its element.
		// A stand-in node used when the page has no matching control is skipped.
		for (const [element, event, callback] of bindings) {
			if (typeof element?.removeEventListener !== "function") {
				continue;
			}
			element.removeEventListener(event, callback);
		}
	};
}
