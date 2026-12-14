/**
 * User-chosen Icecast playback routing. "default" matches goradio's codec-based pick.
 */
export type PlaybackMethodPreference = "default" | "html5" | "mediasource";

/** localStorage key for the listener's playback method preference. */
export const PLAYBACK_METHOD_STORAGE_KEY = "goradio-playback-method";

/** Icecast-metadata-player values goradio exposes in the UI. */
export type IcecastPlaybackMethod = "html5" | "mediasource";

/**
 * Reads the stored playback method preference, or default when unset.
 */
export function readPlaybackMethodPreference(): PlaybackMethodPreference {
	if (typeof localStorage === "undefined") {
		return "default";
	}
	try {
		const stored = localStorage.getItem(PLAYBACK_METHOD_STORAGE_KEY);
		if (stored === "default" || stored === "html5" || stored === "mediasource") {
			return stored;
		}
	} catch {
		// Private mode or blocked storage.
	}
	return "default";
}

/**
 * Persists the listener's playback method preference.
 */
export function writePlaybackMethodPreference(preference: PlaybackMethodPreference): void {
	if (typeof localStorage === "undefined") {
		return;
	}
	try {
		localStorage.setItem(PLAYBACK_METHOD_STORAGE_KEY, preference);
	} catch {
		// Ignore write failures.
	}
}

/**
 * Returns the stream mime substring used to detect Opus/Ogg.
 */
function streamMimeType(snapshot: unknown): string {
	const mimeType = (snapshot as { current?: { mime_type?: unknown } } | null)?.current?.mime_type;
	return typeof mimeType === "string" ? mimeType : "";
}

/**
 * Codec-based playback method when the listener chose default.
 */
export function defaultIcecastPlaybackMethod(snapshot: unknown): IcecastPlaybackMethod | undefined {
	if (streamMimeType(snapshot).includes("ogg")) {
		return "html5";
	}
	return "mediasource";
}

/**
 * Resolves Icecast playerOptions.playbackMethod from a preference and stream snapshot.
 */
export function resolveIcecastPlaybackMethod(
	snapshot: unknown,
	preference: PlaybackMethodPreference,
): IcecastPlaybackMethod | undefined {
	if (preference === "html5") {
		return "html5";
	}
	if (preference === "mediasource") {
		return "mediasource";
	}
	return defaultIcecastPlaybackMethod(snapshot);
}