/**
 * Stateless formatting, metadata, URL, artwork, and buffer helpers for the
 * Goradio player. These functions deliberately do not access the DOM or
 * playback session state, so custom player shells can reuse them safely.
 */
import {
	type PlaybackMethodPreference,
	resolveIcecastPlaybackMethod,
} from "@/core/player/playbackMethodPreference";

import type { PlayerAudioLike, PlayerMetadata, PlayerSong } from "./types";

/**
 * Reports whether a value is a non-null object with string keys.
 */
const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null;

/**
 * Reads a string-keyed property from an unknown value.
 */
const property = (value: unknown, key: string): unknown => (isRecord(value) ? value[key] : undefined);

/**
 * Reads a string property from an unknown value.
 */
const stringProperty = (value: unknown, key: string): string => {
	const result = property(value, key);
	return typeof result === "string" ? result : "";
};

/**
 * Reads a station song from an unknown value.
 */
const asSong = (value: unknown): PlayerSong | null => (isRecord(value) ? (value as PlayerSong) : null);
/**
 * Formats seconds as a stream clock with tenths of a second.
 */
export function formatStreamClock(seconds: unknown) {
	const total = Math.max(0, Number(seconds) || 0);
	const hours = Math.floor(total / 3600);
	const minutes = Math.floor((total % 3600) / 60);
	const secs = (total % 60).toFixed(1).padStart(4, "0");
	if (hours > 0) {
		return `${String(hours).padStart(2, "0")}:${String(minutes).padStart(2, "0")}:${secs}`;
	}
	return `${String(minutes).padStart(2, "0")}:${secs}`;
}

/**
 * Formats a millisecond lag value as seconds for display.
 */
export const formatLagSeconds = (milliseconds: unknown) =>
	`${(Math.max(0, Number(milliseconds) || 0) / 1000).toFixed(1)}s`;

/**
 * Formats the listener's elapsed clock using stream-clock formatting.
 */
export const formatListeningClock = formatStreamClock;

/**
 * Formats a track position in seconds as MM:SS.
 */
export function formatTrackTime(seconds: unknown) {
	const total = Math.max(0, Math.floor(Number(seconds) || 0));
	const minutes = Math.floor(total / 60);
	const remaining = String(total % 60).padStart(2, "0");
	return `${minutes}:${remaining}`;
}

/**
 * Serializes metadata with stable, alphabetic key ordering.
 */
export function formatMetadata(metadata: unknown) {
	const ordered: Record<string, unknown> = {};
	const record = isRecord(metadata) ? metadata : {};
	for (const key of Object.keys(record).sort()) {
		ordered[key] = record[key];
	}
	return JSON.stringify(ordered, null, 1)
		.replace(/\{\n|\n\}/g, "")
		.replace(/^ "|\n "/g, '\n"');
}

/**
 * Reports whether metadata resembles an ICY metadata block.
 */
export const metadataLooksLikeIcyBlock = (metadata: unknown) =>
	Boolean(
		property(metadata, "StreamTitle") ||
		property(metadata, "VENDOR_STRING") ||
		property(metadata, "ENCODER") ||
		property(metadata, "DATE") ||
		property(metadata, "TRACKNUMBER") ||
		property(metadata, "GENRE"),
	);

/**
 * Converts scalar or single-item array values into finite numbers.
 */
export const metadataNumber = (value: unknown): number | null => {
	if (Array.isArray(value)) {
		return metadataNumber(value[0]);
	}
	const number = Number(value);
	return Number.isFinite(number) ? number : null;
};

/**
 * Returns the most specific stable key available for metadata.
 */
export const metadataSongKey = (metadata: unknown) =>
	stringProperty(metadata, "PATH") ||
	stringProperty(metadata, "path") ||
	stringProperty(metadata, "FILENAME") ||
	stringProperty(metadata, "filename") ||
	[
		stringProperty(metadata, "ARTIST") || stringProperty(metadata, "artist"),
		stringProperty(metadata, "TITLE") || stringProperty(metadata, "title"),
	]
		.filter(Boolean)
		.join("\0") ||
	stringProperty(metadata, "StreamTitle");

/**
 * Returns the artist/title key used to detect display changes.
 */
export const metadataDisplayKey = (metadata: unknown) =>
	[
		stringProperty(metadata, "ARTIST") || stringProperty(metadata, "artist"),
		stringProperty(metadata, "TITLE") || stringProperty(metadata, "title"),
	]
		.filter(Boolean)
		.join("\0");

/**
 * Reports whether stream metadata identifies the supplied song.
 */
export function metadataMatchesSong(song: unknown, metadata: unknown) {
	const songRecord = asSong(song);
	if (!songRecord || !isRecord(metadata)) {
		return false;
	}
	const path =
		property(metadata, "PATH") ||
		property(metadata, "path") ||
		property(metadata, "FILENAME") ||
		property(metadata, "filename");
	if (typeof path === "string") {
		if (songRecord.path === path || songRecord.filename === path) {
			return true;
		}
		if (songRecord.path?.endsWith(path) || path.endsWith(songRecord.path || "")) {
			return true;
		}
	}
	const title = property(metadata, "TITLE") || property(metadata, "title");
	const artist = property(metadata, "ARTIST") || property(metadata, "artist");
	if (typeof title === "string" && songRecord.title === title) {
		if (typeof artist !== "string" || songRecord.artist === artist) {
			return true;
		}
	}
	const split = splitStreamTitle(property(metadata, "StreamTitle"));
	if (split?.TITLE && songRecord.title === split.TITLE) {
		if (!split.ARTIST || songRecord.artist === split.ARTIST) {
			return true;
		}
	}
	return playingSongKey(song) === metadataSongKey(metadata);
}

/**
 * Splits a conventional `artist - title` stream title.
 */
export function splitStreamTitle(streamTitle: unknown) {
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
}

/**
 * Returns the best display title from metadata.
 */
export function metadataTitle(metadata: unknown) {
	const title = property(metadata, "TITLE") || property(metadata, "title");
	if (typeof title === "string" && title) {
		return title;
	}
	const split = splitStreamTitle(property(metadata, "StreamTitle"));
	if (split?.TITLE) {
		return split.TITLE;
	}
	return "Nothing playing";
}

/**
 * Returns the artist and album display byline from metadata.
 */
export function metadataByline(metadata: unknown) {
	const artist =
		property(metadata, "ARTIST") ||
		property(metadata, "artist") ||
		splitStreamTitle(property(metadata, "StreamTitle"))?.ARTIST;
	const album = property(metadata, "ALBUM") || property(metadata, "album");
	return [artist, album].filter(Boolean).join(" — ");
}

/**
 * Converts a server playing snapshot into stream metadata.
 */
export function metadataFromPlayingSnapshot(snapshot: unknown): PlayerMetadata | null {
	const song = asSong(property(snapshot, "current"));
	if (!song) {
		return null;
	}
	const metadata: Record<string, unknown> = {
		TITLE: song.title,
		ARTIST: song.artist,
		ALBUM: song.album,
		PATH: song.path,
		FILENAME: song.filename,
	};
	const durationMS = metadataNumber(song.duration) ?? metadataNumber(property(snapshot, "duration"));
	if (durationMS !== null && durationMS > 0) {
		metadata.DURATION = durationMS;
	}
	const positionMS = metadataNumber(property(snapshot, "position"));
	if (positionMS !== null && positionMS >= 0) {
		metadata.POSITION = positionMS;
	}
	return metadata;
}

/**
 * Derives codec and player options from a playing snapshot.
 */
export function streamProfileFromSnapshot(
	snapshot: unknown,
	playbackMethodPreference: PlaybackMethodPreference = "default",
) {
	const mimeType = property(property(snapshot, "current"), "mime_type");
	const mime = typeof mimeType === "string" ? mimeType : "";
	const isOgg = mime.includes("ogg");
	const playbackMethod = resolveIcecastPlaybackMethod(snapshot, playbackMethodPreference);
	const playerOptions: Record<string, unknown> = { metadataTypes: ["icy"] };
	if (playbackMethod) {
		playerOptions.playbackMethod = playbackMethod;
	}
	return {
		isOgg,
		// Mute and hold locally until START_BUFFER_SECONDS are buffered. html5
		// Opus ignores IcecastMetadataPlayer bufferLength; MP3/AAC use MediaSource.
		needsStartupHold: true,
		playerOptions,
	};
}

/**
 * Derives a `/playing` URL from a `/listen` URL.
 */
export function playingURLFromListen(endpoint: unknown) {
	try {
		const url = new URL(String(endpoint), window.location.href);
		if (!url.pathname.endsWith("/listen")) {
			return null;
		}
		url.pathname = url.pathname.replace(/\/listen\/?$/, "/playing");
		return url.toString();
	} catch {
		return null;
	}
}

/**
 * Derives the station ID from a `/stations/{id}/listen` URL.
 */
export function stationIDFromListen(endpoint: unknown) {
	try {
		const url = new URL(String(endpoint), window.location.href);
		const match = url.pathname.match(/\/stations\/([^/]+)\/listen\/?$/);
		return match?.[1] || null;
	} catch {
		return null;
	}
}

/**
 * Derives a station `/info` URL from a `/listen` URL.
 */
export function stationInfoURLFromListen(endpoint: unknown) {
	try {
		const url = new URL(String(endpoint), window.location.href);
		if (!url.pathname.endsWith("/listen")) {
			return null;
		}
		url.pathname = url.pathname.replace(/\/listen\/?$/, "/info");
		return url.toString();
	} catch {
		return null;
	}
}

/**
 * Decodes base64 artwork data into bytes.
 */
export function bytesFromArtworkData(data: unknown) {
	if (typeof data !== "string" || data === "") {
		return null;
	}
	const binary = atob(data);
	return Uint8Array.from(binary, (char) => char.charCodeAt(0));
}

/**
 * Returns the most specific stable key available for a song.
 */
export const playingSongKey = (song: unknown) =>
	stringProperty(song, "path") ||
	stringProperty(song, "filename") ||
	[stringProperty(song, "artist"), stringProperty(song, "title")].filter(Boolean).join("\0");

/** Parses an ICY key/value payload embedded in a metadata string. */
const parseIcyKeyValuePayload = (text: unknown) => {
	if (typeof text !== "string" || !text.includes("='")) {
		return null;
	}
	const parsed: Record<string, unknown> = {};
	let match: RegExpExecArray | null;
	const matcher = /([A-Z_]+)='([^']*)'/g;
	while ((match = matcher.exec(text)) !== null) {
		parsed[match[1]] = match[2];
	}
	return Object.keys(parsed).length > 0 ? parsed : null;
};

/**
 * Normalizes ICY, JSON, and project metadata into one object.
 */
export function parseStreamMetadata(metadata: unknown) {
	if (!metadata || typeof metadata !== "object") {
		return metadata;
	}
	let out: PlayerMetadata = { ...metadata };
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
			if (isRecord(encodedMetadata)) {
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
}

/**
 * Creates a data URL for artwork embedded in a song object.
 */
export function artworkSource(artwork: unknown) {
	const data = property(artwork, "data");
	if (typeof data !== "string" || !data) {
		return "";
	}
	const mimeType = property(artwork, "mime_type");
	return `data:${typeof mimeType === "string" ? mimeType : "image/jpeg"};base64,${data}`;
}

/**
 * Reports whether metadata contains no usable values.
 */
export const metadataIsEmpty = (metadata: unknown) =>
	!isRecord(metadata) || (Object.keys(metadata).length === 0 && !metadata.StreamTitle);

/**
 * Returns decoded audio buffered ahead of the current position.
 */
export function audioBufferAheadMS(audio: unknown) {
	const audioElement = audio as PlayerAudioLike | null;
	if (!audioElement || audioElement.buffered.length === 0) {
		return 0;
	}
	const end = audioElement.buffered.end(audioElement.buffered.length - 1);
	return Math.max(0, (end - audioElement.currentTime) * 1000);
}
