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
export const bindPlayerEvents = (handlers) => {
	const {
		audio,
		cover,
		endpoint,
		onEnded,
		onEndpointChange,
		onLoadedData,
		onPause,
		onPlaying,
		onProgress,
		onWaiting,
		onCoverClick,
	} = handlers;
	const bindings = [
		[cover, "click", onCoverClick],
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
		for (const [element, event, callback] of bindings) {
			element.removeEventListener(event, callback);
		}
	};
};
