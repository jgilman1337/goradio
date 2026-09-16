/**
 * Timer and animation-frame helpers for the Goradio player.
 *
 * Keeping browser scheduling here makes session logic easier to test and keeps
 * timeout cancellation consistent across reconnect and playback flows.
 */

/**
 * Schedules a callback after delay milliseconds.
 *
 * @param {() => void} callback - Function to execute.
 * @param {number} delay - Delay in milliseconds.
 * @returns {number} Browser timeout handle.
 */
export function scheduleTimeout(callback: () => void, delay: number): number {
	return setTimeout(callback, delay);
}

/**
 * Cancels a previously scheduled timeout.
 *
 * @param {number} handle - Browser timeout handle.
 */
export function cancelTimeout(handle: number): void {
	clearTimeout(handle);
}

/**
 * Schedules one callback on the next animation frame.
 *
 * @param {(timestamp: number) => void} callback - Frame callback.
 * @returns {number} Browser animation-frame handle.
 */
export function scheduleAnimationFrame(callback: FrameRequestCallback): number {
	return requestAnimationFrame(callback);
}

/**
 * Repeatedly runs callback on animation frames.
 *
 * @param {(timestamp: number) => void} callback - Frame callback.
 * @returns {() => void} Stops the animation loop.
 */
export function startAnimationLoop(callback: FrameRequestCallback): () => void {
	let handle = 0;

	// Schedule the next frame after each callback completes.
	const frame: FrameRequestCallback = (timestamp) => {
		callback(timestamp);
		handle = scheduleAnimationFrame(frame);
	};
	handle = scheduleAnimationFrame(frame);

	// Cancel the current frame when the session is disposed.
	return () => cancelAnimationFrame(handle);
}
