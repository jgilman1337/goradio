/**
 * Stateless formatting, metadata, URL, artwork, and buffer helpers for the
 * Goradio player. These functions deliberately do not access the DOM or
 * playback session state, so custom player shells can reuse them safely.
 */

/**
 * Formats seconds as a stream clock with tenths of a second.
 */
export const formatStreamClock = (seconds) => {
	const total = Math.max(0, Number(seconds) || 0);
	const hours = Math.floor(total / 3600);
	const minutes = Math.floor((total % 3600) / 60);
	const secs = (total % 60).toFixed(1).padStart(4, "0");
	if (hours > 0) {
		return `${String(hours).padStart(2, "0")}:${String(minutes).padStart(2, "0")}:${secs}`;
	}
	return `${String(minutes).padStart(2, "0")}:${secs}`;
};

/**
 * Formats a millisecond lag value as seconds for display.
 */
export const formatLagSeconds = (milliseconds) => `${(Math.max(0, Number(milliseconds) || 0) / 1000).toFixed(1)}s`;

/**
 * Formats the listener's elapsed clock using stream-clock formatting.
 */
export const formatListeningClock = formatStreamClock;

/**
 * Formats a track position in seconds as MM:SS.
 */
export const formatTrackTime = (seconds) => {
	const total = Math.max(0, Math.floor(Number(seconds) || 0));
	const minutes = Math.floor(total / 60);
	const remaining = String(total % 60).padStart(2, "0");
	return `${minutes}:${remaining}`;
};

/**
 * Serializes metadata with stable, alphabetic key ordering.
 */
export const formatMetadata = (metadata) => {
	const ordered = {};
	for (const key of Object.keys(metadata || {}).sort()) {
		ordered[key] = metadata[key];
	}
	return JSON.stringify(ordered, null, 1)
		.replace(/\{\n|\n\}/g, "")
		.replace(/^ "|\n "/g, '\n"');
};

/**
 * Reports whether metadata resembles an ICY metadata block.
 */
export const metadataLooksLikeIcyBlock = (metadata) =>
	Boolean(
		metadata &&
		(metadata.StreamTitle ||
			metadata.VENDOR_STRING ||
			metadata.ENCODER ||
			metadata.DATE ||
			metadata.TRACKNUMBER ||
			metadata.GENRE),
	);

/**
 * Converts scalar or single-item array values into finite numbers.
 */
export const metadataNumber = (value) => {
	if (Array.isArray(value)) {
		return metadataNumber(value[0]);
	}
	const number = Number(value);
	return Number.isFinite(number) ? number : null;
};

/**
 * Returns the most specific stable key available for metadata.
 */
export const metadataSongKey = (metadata) =>
	metadata?.PATH ||
	metadata?.path ||
	metadata?.FILENAME ||
	metadata?.filename ||
	[metadata?.ARTIST || metadata?.artist, metadata?.TITLE || metadata?.title].filter(Boolean).join("\0") ||
	metadata?.StreamTitle;

/**
 * Returns the artist/title key used to detect display changes.
 */
export const metadataDisplayKey = (metadata) =>
	[metadata?.ARTIST || metadata?.artist, metadata?.TITLE || metadata?.title].filter(Boolean).join("\0");

/**
 * Reports whether stream metadata identifies the supplied song.
 */
export const metadataMatchesSong = (song, metadata) => {
	if (!song || !metadata) {
		return false;
	}
	const path = metadata.PATH || metadata.path || metadata.FILENAME || metadata.filename;
	if (path) {
		if (song.path === path || song.filename === path) {
			return true;
		}
		if (song.path?.endsWith(path) || path.endsWith(song.path || "")) {
			return true;
		}
	}
	const title = metadata.TITLE || metadata.title;
	const artist = metadata.ARTIST || metadata.artist;
	if (title && song.title === title) {
		if (!artist || song.artist === artist) {
			return true;
		}
	}
	const split = splitStreamTitle(metadata.StreamTitle);
	if (split?.TITLE && song.title === split.TITLE) {
		if (!split.ARTIST || song.artist === split.ARTIST) {
			return true;
		}
	}
	return playingSongKey(song) === metadataSongKey(metadata);
};

/**
 * Splits a conventional `artist - title` stream title.
 */
export const splitStreamTitle = (streamTitle) => {
	if (typeof streamTitle !== "string" || streamTitle.includes("='")) {
		return null;
	}
	const sep = streamTitle.indexOf(" - ");
	if (sep <= 0) {
		return null;
	}
	return {
		ARTIST: streamTitle.slice(0, sep).trim(),
		TITLE: streamTitle.slice(sep + 3).trim(),
	};
};

/**
 * Returns the best display title from metadata.
 */
export const metadataTitle = (metadata) => {
	if (metadata?.TITLE || metadata?.title) {
		return metadata.TITLE || metadata.title;
	}
	const split = splitStreamTitle(metadata?.StreamTitle);
	if (split?.TITLE) {
		return split.TITLE;
	}
	return "Nothing playing";
};

/**
 * Returns the artist and album display byline from metadata.
 */
export const metadataByline = (metadata) => {
	const artist = metadata?.ARTIST || metadata?.artist || splitStreamTitle(metadata?.StreamTitle)?.ARTIST;
	const album = metadata?.ALBUM || metadata?.album;
	return [artist, album].filter(Boolean).join(" — ");
};

/**
 * Converts a server playing snapshot into stream metadata.
 */
export const metadataFromPlayingSnapshot = (snapshot) => {
	const song = snapshot?.current;
	if (!song) {
		return null;
	}
	const metadata = {
		TITLE: song.title,
		ARTIST: song.artist,
		ALBUM: song.album,
		PATH: song.path,
		FILENAME: song.filename,
	};
	const durationMS = metadataNumber(song.duration) ?? metadataNumber(snapshot?.duration);
	if (durationMS !== null && durationMS > 0) {
		metadata.DURATION = durationMS;
	}
	const positionMS = metadataNumber(snapshot?.position);
	if (positionMS !== null && positionMS >= 0) {
		metadata.POSITION = positionMS;
	}
	return metadata;
};

/**
 * Derives codec and player options from a playing snapshot.
 */
export const streamProfileFromSnapshot = (snapshot) => {
	const mimeType = snapshot?.current?.mime_type || "";
	const isOgg = mimeType.includes("ogg");
	return {
		isOgg,
		// html5 Opus ignores IcecastMetadataPlayer bufferLength; pause
		// locally until the element has START_BUFFER_SECONDS buffered.
		needsStartupHold: isOgg,
		playerOptions: isOgg ? { metadataTypes: ["icy"], playbackMethod: "html5" } : { metadataTypes: ["icy"] },
	};
};

/**
 * Derives a `/playing` URL from a `/listen` URL.
 */
export const playingURLFromListen = (endpoint) => {
	try {
		const url = new URL(endpoint, window.location.href);
		if (!url.pathname.endsWith("/listen")) {
			return null;
		}
		url.pathname = url.pathname.replace(/\/listen\/?$/, "/playing");
		return url.toString();
	} catch {
		return null;
	}
};

/**
 * Derives the station ID from a `/stations/{id}/listen` URL.
 */
export const stationIDFromListen = (endpoint) => {
	try {
		const url = new URL(endpoint, window.location.href);
		const match = url.pathname.match(/\/stations\/([^/]+)\/listen\/?$/);
		return match?.[1] || null;
	} catch {
		return null;
	}
};

/**
 * Derives a station `/info` URL from a `/listen` URL.
 */
export const stationInfoURLFromListen = (endpoint) => {
	try {
		const url = new URL(endpoint, window.location.href);
		if (!url.pathname.endsWith("/listen")) {
			return null;
		}
		url.pathname = url.pathname.replace(/\/listen\/?$/, "/info");
		return url.toString();
	} catch {
		return null;
	}
};

/**
 * Decodes base64 artwork data into bytes.
 */
export const bytesFromArtworkData = (data) => {
	if (typeof data !== "string" || data === "") {
		return null;
	}
	const binary = atob(data);
	return Uint8Array.from(binary, (char) => char.charCodeAt(0));
};

/**
 * Returns the most specific stable key available for a song.
 */
export const playingSongKey = (song) =>
	song?.path || song?.filename || [song?.artist, song?.title].filter(Boolean).join("\0");

/** Parses an ICY key/value payload embedded in a metadata string. */
const parseIcyKeyValuePayload = (text) => {
	if (typeof text !== "string" || !text.includes("='")) {
		return null;
	}
	const parsed = {};
	for (const match of text.matchAll(/([A-Z_]+)='([^']*)'/g)) {
		parsed[match[1]] = match[2];
	}
	return Object.keys(parsed).length > 0 ? parsed : null;
};

/**
 * Normalizes ICY, JSON, and project metadata into one object.
 */
export const parseStreamMetadata = (metadata) => {
	if (!metadata || typeof metadata !== "object") {
		return metadata;
	}
	let out = { ...metadata };
	for (const value of Object.values(metadata)) {
		if (typeof value !== "string" || !value.includes("='")) {
			continue;
		}
		const icy = parseIcyKeyValuePayload(value);
		if (icy) {
			out = { ...out, ...icy };
		}
	}
	const streamTitle = out.StreamTitle;
	if (typeof streamTitle === "string") {
		try {
			const encodedMetadata = JSON.parse(streamTitle);
			if (encodedMetadata && typeof encodedMetadata === "object") {
				out = { ...out, ...encodedMetadata };
			}
		} catch {
			const icy = parseIcyKeyValuePayload(streamTitle);
			if (icy) {
				out = { ...out, ...icy };
			}
		}
	}
	const split = splitStreamTitle(out.StreamTitle);
	if (split) {
		if (!out.TITLE && !out.title) {
			out.TITLE = split.TITLE;
		}
		if (!out.ARTIST && !out.artist) {
			out.ARTIST = split.ARTIST;
		}
	}
	return out;
};

/**
 * Creates a data URL for artwork embedded in a song object.
 */
export const artworkSource = (artwork) => {
	if (!artwork?.data) {
		return "";
	}
	return `data:${artwork.mime_type || "image/jpeg"};base64,${artwork.data}`;
};

/**
 * Reports whether metadata contains no usable values.
 */
export const metadataIsEmpty = (metadata) => !metadata || (Object.keys(metadata).length === 0 && !metadata.StreamTitle);

/**
 * Returns decoded audio buffered ahead of the current position.
 */
export const audioBufferAheadMS = (audio) => {
	if (!audio || audio.buffered.length === 0) {
		return 0;
	}
	const end = audio.buffered.end(audio.buffered.length - 1);
	return Math.max(0, (end - audio.currentTime) * 1000);
};
