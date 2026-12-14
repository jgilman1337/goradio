import IcecastMetadataPlayer from "icecast-metadata-player";

import {
	CONNECTION_RETRY_MAX_MS,
	CONNECTION_RETRY_MIN_MS,
	LIBRARY_RETRY_REBUILD_MS,
	LIVE_BUFFER_TARGET_SECONDS,
	LIVE_BUFFER_TRIM_HYSTERESIS_SECONDS,
	MAX_QUEUE_SLOTS,
	OPUS_BOUNDARY_SLACK_MS,
	QUEUE_MARQUEE_PAUSE_MS,
	QUEUE_MARQUEE_SPEED_PX_PER_SECOND,
	STARTUP_BUFFER_TIMEOUT_SECONDS,
	START_BUFFER_SECONDS,
} from "./consts";
import { bindPlayerEvents } from "./events";
import { cancelTimeout, scheduleAnimationFrame, scheduleTimeout, startAnimationLoop } from "./timers";
import {
	type PlayerMetadata,
	type PlayerOptions,
	type PlayerPlaybackState,
	type PlayerPresentation,
	type PlayerQueueItem,
	type PlayerSession,
	type PlayerSnapshot,
	type PlayerSong,
	type PlayerSongChangeCallback,
	type PlayerSongChangeEvent,
	type PlayerSongChangeRegistration,
	type PlayerStationEvent,
	type PlayerStreamMetadataRow,
	type PlayerStreamProfile,
	type PlayerStreamSession,
	type ServerSnapshot,
	isPlayerStationEvent,
} from "./types";
import { readPlaybackMethodPreference } from "./playbackMethodPreference";
import {
	artworkSource,
	audioBufferAheadMS,
	bytesFromArtworkData,
	formatLagSeconds,
	formatListeningClock,
	formatMetadata,
	formatStreamClock,
	formatTrackTime,
	metadataByline,
	metadataDisplayKey,
	metadataFromPlayingSnapshot,
	metadataIsEmpty,
	metadataLooksLikeIcyBlock,
	metadataMatchesSong,
	metadataNumber,
	metadataSongKey,
	metadataTitle,
	parseStreamMetadata,
	playingSongKey,
	playingURLFromListen,
	splitStreamTitle,
	stationIDFromListen,
	stationInfoURLFromListen,
	streamProfileFromSnapshot,
} from "./utils";

/**
 * DOM bindings supplied by the player component.
 */
interface PlayerElementBindings {
	[key: string]: HTMLElement | HTMLInputElement | undefined;
	/** Stream endpoint input. */
	endpoint?: HTMLInputElement;
	/** Audio playback element. */
	audio?: HTMLAudioElement;
}

/**
 * Minimal metadata player API used by the session.
 */
interface MetadataPlayer {
	/** Queue of metadata updates waiting for playback. */
	metadataQueue?: Array<{ metadata: unknown; timestampOffset: number }>;
	/** Starts playback. */
	play: () => Promise<unknown>;
	/** Stops playback. */
	stop: () => Promise<unknown>;
	/** Detaches the audio element. */
	detachAudioElement: () => Promise<unknown>;
}

/**
 * Common surface for optional presentation nodes.
 */
interface PresentationElement {
	/** Sets an event listener. */
	addEventListener: (...args: never[]) => void;
	/** Removes an event listener. */
	removeEventListener: (...args: never[]) => void;
	/** CSS class controls. */
	classList: { toggle: (className: string, force?: boolean) => void };
	/** Hidden presentation state. */
	hidden: boolean;
	/** Element markup. */
	innerHTML: string;
	/** Finds descendant nodes. */
	querySelectorAll: (selector: string) => NodeListOf<HTMLElement>;
	/** Replaces child nodes. */
	replaceChildren: (...nodes: Node[]) => void;
	/** Sets an attribute. */
	setAttribute: (name: string, value: string) => void;
	/** Image source. */
	src: string;
	/** Width style. */
	style: { width: string };
	/** Text presentation. */
	textContent: string | null;
}

/**
 * Reads a property from an unknown object.
 */
const property = (value: unknown, key: string): unknown =>
	typeof value === "object" && value !== null ? (value as Record<string, unknown>)[key] : undefined;

declare global {
	/**
	 * Optional diagnostics exposed for browser debugging.
	 */
	interface Window {
		debugStreamLag?: () => unknown;
	}
}

/**
 * Owns one Goradio playback session and its DOM event orchestration.
 *
 * The public constructor lives in main.js; keeping session implementation here
 * leaves the public entry small while preserving one stateful initializer.
 */

/**
 * Initializes a playback session with the supplied stream and UI bindings.
 *
 * @param {object} options - Session configuration and optional DOM elements.
 * @returns {object} The session API consumed by the public player wrapper.
 */
export function initGoradioPlayer(options: PlayerOptions = {}): PlayerSession {
	const startupBufferSeconds = Math.max(0.1, options.startupBufferSeconds ?? START_BUFFER_SECONDS);
	const startupBufferMS = startupBufferSeconds * 1000;
	const startupBufferTimeoutMS =
		Math.max(0.1, options.startupBufferTimeoutSeconds ?? STARTUP_BUFFER_TIMEOUT_SECONDS) * 1000;
	const playbackMethodPreference = options.playbackMethodPreference ?? readPlaybackMethodPreference();
	/** Builds a stream profile using the listener's playback method preference. */
	const streamProfile = (snapshot: PlayerSnapshot | null | undefined) =>
		streamProfileFromSnapshot(snapshot, playbackMethodPreference);
	let icecastMetadataPlayer: MetadataPlayer | null = null;
	let metadataArtworkURL: string | null;
	let displayedArtworkKey = "";
	let playingArtworkEndpoint = "";
	let artworkRequestGeneration = 0;
	let trackDurationMS = 0;
	let trackAnchorMS = 0;
	/** While true, the displayed track position stays at the start. */
	let playheadHeld = false;
	let trackClockStartedAt = 0;
	let speakersActive = false;
	let boundaryLagMS = 0;
	let audioSongStartTime = 0;
	let currentMetadataSongKey = "";
	let heardSongKey = "";
	let lastArtworkDisplayKey = "";
	let lastHeardMetadata: PlayerMetadata | null = null;
	let pendingHeardMetadata: PlayerMetadata | null = null;
	let beforeSongChangeSongKey = "";
	let beforeSongChangeFired = new Set<number>();
	let afterSongChangeTimers: number[] = [];
	let songChangeGeneration = 0;
	const beforeSongChangeRegistry: PlayerSongChangeRegistration[] = [];
	const songChangeRegistry: PlayerSongChangeRegistration[] = [];
	const afterSongChangeRegistry: PlayerSongChangeRegistration[] = [];
	let clientSongEpoch: number | null = null;
	let serverSnapshot: ServerSnapshot | null = null;
	let stationID: string | null = null;
	let stationManifest: PlayerMetadata | null = null;
	let stationPlaying: PlayerSnapshot | null = null;
	/** Snapshot waiting until the heard audio catches the station song change. */
	let pendingStationSongChange: PlayerSnapshot | null = null;
	let displayPhase: "connecting" | "loading" | "reconnecting" | "click-to-play" | "ready" = "connecting";
	let identityTitle = "Connecting…";
	let mediaSessionActionsBound = false;
	let mediaSessionKey = "";
	let mediaSessionPositionAt = 0;
	let identityByline = "";
	let metadataText = "";
	let artworkSrc = "";
	let artworkHidden = true;
	let bufferingCover = false;
	let elapsedLabel = "--:--";
	let durationLabel = "--:--";
	let progressRatio = 0;
	let listeningLabel = "00:00.0";
	let lagLabel = "0.0s";
	let bufferLabel = "0.0s";
	let lagDebugText = "";
	let queueItems: PlayerQueueItem[] = [];
	let extraQueueCount = 0;
	let streamMetadataRows: PlayerStreamMetadataRow[] = [];

	// Use no-op DOM behavior for optional presentation elements. This keeps
	// playback independent from artwork, metadata, queue, and control markup.
	/**
	 * Creates a no-op presentation element for omitted UI bindings.
	 */
	const optionalElement = (): PresentationElement =>
		({
			addEventListener: () => {},
			removeEventListener: () => {},
			classList: { toggle: () => {} },
			hidden: true,
			innerHTML: "",
			querySelectorAll: () => [],
			replaceChildren: () => {},
			setAttribute: () => {},
			src: "",
			style: { width: "" },
			textContent: "",
		}) as unknown as PresentationElement;
	// html5 Opus ICY onMetadata is scheduled from codec/wall clocks, not
	// audio.currentTime, so next-track tags arrive while the previous
	// song is still in the element buffer.
	/**
	 * Projects a server snapshot position onto the current browser clock.
	 */
	const extrapolateServerPositionMS = (snapshot: ServerSnapshot): number => {
		if (!snapshot) {
			return 0;
		}
		return snapshot.positionMS + (performance.now() - snapshot.receivedAt);
	};

	/**
	 * Stores a normalized live-edge snapshot for diagnostics.
	 */
	const updateServerSnapshot = (snapshot: PlayerSnapshot | null | undefined): void => {
		if (!snapshot) {
			return;
		}
		const positionMS = metadataNumber(snapshot?.position);
		const serverUptimeMS = metadataNumber(snapshot?.server_uptime);
		if (positionMS === null || serverUptimeMS === null) {
			return;
		}
		serverSnapshot = {
			playing: Boolean(snapshot.playing),
			positionMS,
			serverUptimeMS,
			receivedAt: performance.now(),
			songEpoch: metadataNumber(snapshot?.song_epoch),
			songKey: playingSongKey(snapshot.current),
		};
		const nextSnapshot = serverSnapshot;
		if (nextSnapshot.songKey === currentMetadataSongKey) {
			clientSongEpoch = nextSnapshot.songEpoch;
		}
	};

	/**
	 * Calculates the listener's delay from the live station edge.
	 */
	const streamLagMS = (audio: HTMLAudioElement) => {
		if (!serverSnapshot?.playing || !audio || !speakersActive) {
			return 0;
		}
		const clientPositionMS = currentTrackPositionMS(audio);
		if (serverSnapshot.songKey === currentMetadataSongKey) {
			return Math.max(0, extrapolateServerPositionMS(serverSnapshot) - clientPositionMS);
		}
		if (clientSongEpoch !== null && serverSnapshot.songEpoch === clientSongEpoch + 1 && trackDurationMS > 0) {
			return Math.max(0, trackDurationMS - clientPositionMS + extrapolateServerPositionMS(serverSnapshot));
		}
		return 0;
	};

	// Format: HH:MM:SS.S (or MM:SS.S for less than 1 hour)
	/**
	 * Reports whether the title is in a connection state.
	 */
	const displayIsTransitional = () =>
		displayPhase === "connecting" || displayPhase === "reconnecting" || displayPhase === "loading";

	/**
	 * Starts the displayed playhead at the beginning of the song now on the station.
	 * A skip or natural advance must not keep the previous song's elapsed time.
	 */
	const resetPlayheadClock = () => {
		trackAnchorMS = 0;
		// An explicit skip hold parks the bar at 0:00. A natural advance
		// starts the new song's clock while audio is already playing.
		trackClockStartedAt = !playheadHeld && speakersActive ? performance.now() : 0;
		// Opus uses one continuous media timeline. Offset it so the bar reads 0:00.
		if (usesAudioTimeline() && audioElement) {
			audioSongStartTime = audioElement.currentTime;
		} else {
			audioSongStartTime = 0;
		}
		elapsedLabel = formatTrackTime(0);
		progressRatio = 0;
	};

	/**
	 * Runs the displayed playhead from the current anchor.
	 * The first page load starts here, before the listener presses play.
	 */
	const beginDisplayClock = () => {
		if (playheadHeld || trackClockStartedAt > 0) {
			return;
		}
		trackClockStartedAt = performance.now();
	};

	/**
	 * Aligns the displayed position with the station live edge.
	 */
	const syncLiveJoinPosition = (snapshot: PlayerSnapshot | null | undefined, profile: PlayerStreamProfile) => {
		if (!snapshot) {
			return;
		}
		const metadata = metadataFromPlayingSnapshot(snapshot);
		const songKey = playingSongKey(snapshot?.current);
		const positionMS = metadataNumber(snapshot?.position);
		const songEpoch = metadataNumber(snapshot?.song_epoch);
		const durationMS = metadataNumber(metadata?.DURATION);
		if (durationMS !== null && durationMS > 0) {
			trackDurationMS = durationMS;
		}
		if (songKey) {
			heardSongKey = songKey;
			currentMetadataSongKey = songKey;
		}
		if (songEpoch !== null) {
			clientSongEpoch = songEpoch;
		}
		if (positionMS === null || positionMS < 0) {
			return;
		}
		if (profile?.isOgg) {
			// Map the element timeline to the station position from /playing.
			audioSongStartTime = audioElement.currentTime - positionMS / 1000;
			beginDisplayClock();
			applyJoinPositionLabels(positionMS);
			return;
		}
		trackAnchorMS = positionMS;
		trackClockStartedAt = 0;
		beginDisplayClock();
		applyJoinPositionLabels(positionMS);
	};

	/**
	 * Paints the progress bar for a mid-song join before audible playback starts.
	 */
	const applyJoinPositionLabels = (positionMS: number) => {
		elapsedLabel = formatTrackTime(positionMS / 1000);
		progressRatio = trackDurationMS > 0 ? Math.min(1, positionMS / trackDurationMS) : 0;
		syncPresentation();
	};

	/**
	 * Seeds the UI from a station snapshot before ICY metadata arrives.
	 */
	const seedDisplayFromPlaying = (snapshot: PlayerSnapshot | null | undefined) => {
		if (!snapshot) {
			return;
		}
		updateServerSnapshot(snapshot);
		renderPlayingQueue(snapshot);
		const metadata = metadataFromPlayingSnapshot(snapshot);
		if (!metadata) {
			return;
		}
		lastArtworkDisplayKey = metadataDisplayKey(metadata);
		if (displayIsTransitional()) {
			renderIdentity(metadata);
		}
		const durationMS = metadataNumber(metadata.DURATION);
		if (durationMS !== null && durationMS > 0) {
			trackDurationMS = durationMS;
		}
		syncLiveJoinPosition(snapshot, streamProfile(snapshot));
		const song = snapshot.current;
		const art = song?.artwork;
		if (art?.data) {
			showArtworkBytes(art.data, art.mime_type, playingSongKey(song));
		}
	};

	/**
	 * Returns the station snapshot now-playing UI should treat as live.
	 */
	const activeStationSnapshot = (): PlayerSnapshot | null => pendingStationSongChange ?? stationPlaying;

	/**
	 * Reports whether a song change should wait for the buffered audio boundary.
	 */
	const shouldDeferStationSongChange = (snapshot: PlayerSnapshot): boolean => {
		if (startupHoldActive() || !speakersActive) {
			return false;
		}
		updateServerSnapshot(snapshot);
		return streamLagMS(audioElement) > OPUS_BOUNDARY_SLACK_MS;
	};

	/**
	 * Drops a deferred station song change without applying it.
	 */
	const clearPendingStationSongChange = () => {
		pendingStationSongChange = null;
	};

	/**
	 * Pushes one song-change snapshot through presentation, queue, and callbacks.
	 */
	const commitStationSongChange = (snapshot: PlayerSnapshot, hadSong: boolean) => {
		const nextEpoch = metadataNumber(snapshot.song_epoch);
		const nextKey = playingSongKey(snapshot.current);
		const displayAlreadyOnSong = Boolean(nextKey) && nextKey === heardSongKey && nextKey === currentMetadataSongKey;

		stationPlaying = snapshot;
		if (streamSession) {
			streamSession.snapshot = snapshot;
		}
		clearPendingStationSongChange();
		renderPlayingQueue(snapshot);
		updateServerSnapshot(snapshot);
		notifyStationUpdate();
		options.onSnapshot?.(snapshot);

		// Drop a buffered boundary from the song that just ended.
		pendingHeardMetadata = null;
		if (nextEpoch !== null) {
			clientSongEpoch = nextEpoch;
		}
		if (nextKey) {
			heardSongKey = nextKey;
			currentMetadataSongKey = nextKey;
		}

		if (displayAlreadyOnSong) {
			syncPresentation();
			return;
		}

		if (hadSong) {
			// EOF and other station song changes start at 0:00 and keep moving.
			// Parking the bar here left custom players stuck at the beginning,
			// because only the skip control calls resetPlayhead. That control
			// still holds the bar itself while it shows Loading...
			resetPlayheadClock();
		} else {
			// A refresh is not a skip. Join the live position and start the bar now.
			playheadHeld = false;
			syncLiveJoinPosition(snapshot, streamProfile(snapshot));
		}
		if (metadataArtworkURL) {
			URL.revokeObjectURL(metadataArtworkURL);
			metadataArtworkURL = "";
		}
		artworkHidden = true;
		artworkSrc = "";
		displayedArtworkKey = "";

		const metadata = metadataFromPlayingSnapshot(snapshot);
		if (!metadata) {
			identityTitle = "";
			identityByline = "";
			metadataText = "";
			lastHeardMetadata = null;
			trackDurationMS = 0;
			durationLabel = "--:--";
			syncPresentation();
			return;
		}
		// The new song starts at zero. Keep the snapshot position from driving the bar.
		delete metadata.POSITION;
		lastHeardMetadata = metadata;
		lastArtworkDisplayKey = metadataDisplayKey(metadata);
		metadataText = formatMetadata(metadata);
		renderIdentity(metadata);
		const durationMS = metadataNumber(metadata.DURATION);
		if (durationMS !== null && durationMS > 0) {
			trackDurationMS = durationMS;
			durationLabel = formatTrackTime(durationMS / 1000);
		} else {
			trackDurationMS = 0;
			durationLabel = "--:--";
		}
		const art = snapshot.current?.artwork;
		if (art?.data) {
			showArtworkBytes(art.data, art.mime_type, nextKey);
			return;
		}
		displayedArtworkKey = nextKey;
		syncPresentation();
	};

	/**
	 * Applies a deferred station song change once audio reaches the boundary.
	 */
	const maybeCommitPendingStationSongChange = () => {
		if (!pendingStationSongChange) {
			return;
		}
		const snapshot = pendingStationSongChange;
		updateServerSnapshot(snapshot);
		const lagMS = streamLagMS(audioElement);
		const pendingKey = playingSongKey(snapshot.current);
		const heardKey = currentMetadataSongKey || (lastHeardMetadata ? metadataSongKey(lastHeardMetadata) : "");
		const heardCaughtUp = Boolean(pendingKey) && Boolean(heardKey) && pendingKey === heardKey;
		if (lagMS > OPUS_BOUNDARY_SLACK_MS && !heardCaughtUp) {
			return;
		}
		const hadSong = stationPlaying != null;
		commitStationSongChange(snapshot, hadSong);
	};

	/**
	 * Applies a station snapshot to the queue and, when the song changed, now playing.
	 * Skips, filler cuts, and natural advances all arrive as a new song epoch.
	 */
	const applyStationSnapshot = (snapshot: PlayerSnapshot) => {
		const hadSong = stationPlaying != null;
		const previousEpoch = metadataNumber(stationPlaying?.song_epoch);
		const nextEpoch = metadataNumber(snapshot.song_epoch);
		const previousKey = playingSongKey(stationPlaying?.current);
		const nextKey = playingSongKey(snapshot.current);
		const songChanged = !hadSong || previousEpoch !== nextEpoch || previousKey !== nextKey;

		if (!songChanged) {
			stationPlaying = snapshot;
			if (streamSession) {
				streamSession.snapshot = snapshot;
			}
			renderPlayingQueue(snapshot);
			updateServerSnapshot(snapshot);
			notifyStationUpdate();
			options.onSnapshot?.(snapshot);
			syncPresentation();
			return;
		}

		if (shouldDeferStationSongChange(snapshot)) {
			pendingStationSongChange = snapshot;
			if (streamSession) {
				streamSession.snapshot = snapshot;
			}
			updateServerSnapshot(snapshot);
			return;
		}

		clearPendingStationSongChange();
		commitStationSongChange(snapshot, hadSong);
	};

	/**
	 * Reports whether heard metadata still describes a song the station has already left.
	 */
	const heardMetadataLagsStation = (metadata: PlayerMetadata) => {
		const snapshot = activeStationSnapshot();
		const song = snapshot?.current;
		if (!song) {
			return false;
		}
		return !metadataMatchesSong(song, metadata);
	};

	/**
	 * Displays decoded artwork and releases the previous object URL.
	 */
	const showArtworkBytes = (data: unknown, mimeType: unknown, key: string) => {
		if (key && key === displayedArtworkKey) {
			return;
		}
		const bytes = bytesFromArtworkData(data);
		if (!bytes || bytes.length === 0) {
			return;
		}
		if (metadataArtworkURL) {
			URL.revokeObjectURL(metadataArtworkURL);
		}
		metadataArtworkURL = URL.createObjectURL(
			new Blob([bytes], { type: typeof mimeType === "string" ? mimeType : "image/jpeg" }),
		);
		artworkSrc = metadataArtworkURL;
		artworkHidden = false;
		syncPresentation();
		if (key) {
			displayedArtworkKey = key;
		}
	};

	/**
	 * Matches heard metadata to a song in a station snapshot.
	 */
	const songFromPlayingSnapshot = (snapshot: PlayerSnapshot | null | undefined, metadata: PlayerMetadata) => {
		const songs = [
			snapshot?.current,
			...(snapshot?.queue?.previous || []),
			...(snapshot?.queue?.next || []),
		].filter((song): song is PlayerSong => Boolean(song));
		const pathValue = metadata.PATH || metadata.path || metadata.FILENAME || metadata.filename;
		if (typeof pathValue === "string") {
			const match = songs.find(
				(song: PlayerSong) =>
					song.path === pathValue ||
					song.filename === pathValue ||
					song.path?.endsWith(pathValue) ||
					pathValue.endsWith(song.path || "") ||
					song.filename === metadata?.FILENAME ||
					song.filename === metadata?.filename,
			);
			if (match) {
				return match;
			}
		}
		const title = metadata.TITLE || metadata.title;
		const artist = metadata.ARTIST || metadata.artist;
		if (typeof title === "string") {
			const match = songs.find(
				(song: PlayerSong) => song.title === title && (typeof artist !== "string" || song.artist === artist),
			);
			if (match) {
				return match;
			}
		}
		const split = splitStreamTitle(metadata.StreamTitle);
		if (split?.TITLE) {
			const match = songs.find(
				(song: PlayerSong) => song.title === split.TITLE && (!split.ARTIST || song.artist === split.ARTIST),
			);
			if (match) {
				return match;
			}
		}
		return songs.find((song: unknown) => metadataMatchesSong(song, metadata)) || null;
	};

	/**
	 * Fetches artwork for the song currently heard by the user.
	 */
	const fetchPlayingArtworkOnSongChange = async (metadata: PlayerMetadata) => {
		const playingURL = playingURLFromListen(playingArtworkEndpoint);
		if (!playingURL) {
			return;
		}
		const requestGeneration = ++artworkRequestGeneration;
		const requestedSongKey = metadataSongKey(metadata);
		try {
			const response = await fetch(playingURL, { cache: "no-store" });
			if (!response.ok) {
				return;
			}
			const snapshot = (await response.json()) as PlayerSnapshot;
			const incomingEpoch = metadataNumber(snapshot.song_epoch);
			const currentEpoch = metadataNumber(activeStationSnapshot()?.song_epoch);
			if (
				requestGeneration !== artworkRequestGeneration ||
				(requestedSongKey && requestedSongKey !== currentMetadataSongKey) ||
				(currentEpoch !== null && incomingEpoch !== null && incomingEpoch < currentEpoch) ||
				heardMetadataLagsStation(metadata)
			) {
				return;
			}
			if (streamSession) {
				streamSession.snapshot = snapshot;
			}
			stationPlaying = snapshot;
			updateServerSnapshot(snapshot);
			renderPlayingQueue(snapshot);
			notifyStationUpdate();
			const song = songFromPlayingSnapshot(snapshot, metadata);
			if (!song || !metadataMatchesSong(song, metadata)) {
				return;
			}
			const art = song?.artwork;
			if (art?.data) {
				showArtworkBytes(art.data, art.mime_type, playingSongKey(song));
			}
		} catch (error: unknown) {
			// Non-goradio endpoints have no /playing snapshot.
		}
	};

	/**
	 * Renders the upcoming queue supplied by the station snapshot.
	 */
	const renderPlayingQueue = (snapshot: PlayerSnapshot | null | undefined) => {
		const songs = snapshot?.queue?.next || [];
		const visible = songs.slice(0, MAX_QUEUE_SLOTS);
		queueItems = visible.map((song: PlayerSong) => ({
			title: song.title || "Untitled",
			artworkSrc: artworkSource(song.artwork) || "",
		}));
		extraQueueCount = Math.max(0, songs.length - visible.length);
		const slots = visible.map((song: PlayerSong, index: number) => {
			const slot = document.createElement("div");
			slot.className = "slot";

			const tile = document.createElement("div");
			tile.className = "tile";
			const source = queueItems[index]?.artworkSrc;
			if (source) {
				const image = document.createElement("img");
				image.src = source;
				image.alt = song.title || "Upcoming track";
				tile.append(image);
			}

			const title = document.createElement("div");
			title.className = "tile-title";
			const titleInner = document.createElement("span");
			titleInner.className = "tile-title-inner";
			const titleCopy = document.createElement("span");
			titleCopy.className = "tile-title-copy";
			titleCopy.textContent = queueItems[index]?.title || "Untitled";
			titleInner.append(titleCopy);
			title.append(titleInner);
			title.title = titleCopy.textContent;
			slot.append(tile, title);
			return slot;
		});
		if (extraQueueCount > 0) {
			const slot = document.createElement("div");
			slot.className = "slot";
			const tile = document.createElement("div");
			tile.className = "tile tile-more";
			tile.textContent = `+ ${extraQueueCount} more`;
			slot.append(tile);
			slots.push(slot);
		}
		metadataQueueEl.replaceChildren(...slots);
		syncPresentation();
		scheduleAnimationFrame(() => {
			for (const title of metadataQueueEl.querySelectorAll(".tile-title")) {
				const inner = title.querySelector(".tile-title-inner");
				const copy = title.querySelector(".tile-title-copy");
				if (!inner || !copy || copy.scrollWidth <= title.clientWidth) {
					continue;
				}
				inner.append(copy.cloneNode(true));
				title.classList.add("is-marquee");
				if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
					continue;
				}
				const distance = copy.getBoundingClientRect().width;
				const pauseForMS = QUEUE_MARQUEE_PAUSE_MS;
				const moveMS = Math.round((distance / QUEUE_MARQUEE_SPEED_PX_PER_SECOND) * 1000);
				const duration = pauseForMS * 2 + moveMS;
				inner.animate(
					[
						{ transform: "translateX(0)" },
						{ transform: "translateX(0)", offset: pauseForMS / duration },
						{
							transform: `translateX(-${distance}px)`,
							offset: (pauseForMS + moveMS) / duration,
						},
						{ transform: `translateX(-${distance}px)` },
					],
					{ duration, easing: "linear", iterations: Infinity },
				);
			}
		});
	};

	/**
	 * Associates artwork refreshes with a listen endpoint.
	 */
	const startPlayingArtwork = (endpoint: string) => {
		playingArtworkEndpoint = endpoint;
		displayedArtworkKey = "";
	};

	/**
	 * Reports whether playback position comes from the audio timeline.
	 */
	const usesAudioTimeline = () => streamSession?.profile?.isOgg;

	/**
	 * Returns the current heard position in milliseconds.
	 */
	const currentTrackPositionMS = (audio: HTMLAudioElement) => {
		if (playheadHeld) {
			// Keep the Opus offset pinned so the bar cannot creep during Loading...
			if (usesAudioTimeline() && audio) {
				audioSongStartTime = audio.currentTime;
			}
			return 0;
		}
		if (usesAudioTimeline() && audio) {
			return Math.max(0, (audio.currentTime - audioSongStartTime) * 1000);
		}
		let positionMS = trackAnchorMS;
		if (trackClockStartedAt > 0) {
			positionMS += performance.now() - trackClockStartedAt;
		}
		if (trackDurationMS > 0) {
			positionMS = Math.min(positionMS, trackDurationMS);
		}
		return Math.max(0, positionMS);
	};

	/**
	 * Returns the current track duration including buffered audio when needed.
	 */
	const currentTrackDurationMS = (audio: HTMLAudioElement) => {
		if (!usesAudioTimeline() || !audio) {
			return trackDurationMS;
		}
		const positionMS = currentTrackPositionMS(audio);
		const heardExtentMS = positionMS + audioBufferAheadMS(audio);
		if (trackDurationMS > 0) {
			return Math.max(trackDurationMS, heardExtentMS);
		}
		return heardExtentMS;
	};

	/**
	 * Returns a non-negative hook delay in milliseconds.
	 */
	const songChangeHookDelayMS = (delayMS: unknown): number => Math.max(0, Number(delayMS) || 0);

	/**
	 * Adds a callback to a song-change registry and returns its unregister function.
	 */
	const registerSongChangeCallback = (
		registry: PlayerSongChangeRegistration[],
		callback: PlayerSongChangeCallback,
		delayMS = 0,
	) => {
		const registration: PlayerSongChangeRegistration = { callback, delayMS };
		registry.push(registration);
		return () => {
			const index = registry.indexOf(registration);
			if (index >= 0) {
				registry.splice(index, 1);
			}
		};
	};

	/**
	 * Cancels delayed song-change work for the current session generation.
	 */
	const cancelSongChangeHooks = () => {
		for (const timer of afterSongChangeTimers) {
			cancelTimeout(timer);
		}
		afterSongChangeTimers = [];
		songChangeGeneration++;
		beforeSongChangeSongKey = "";
		beforeSongChangeFired = new Set<number>();
	};

	/**
	 * Schedules the configured after-boundary hook.
	 */
	const scheduleAfterSongChangeHook = (event: PlayerSongChangeEvent) => {
		const registrations = [...songChangeRegistry, ...afterSongChangeRegistry];
		if (registrations.length === 0) {
			return;
		}
		const generation = songChangeGeneration;
		for (const registration of registrations) {
			const timer = scheduleTimeout(() => {
				afterSongChangeTimers = afterSongChangeTimers.filter((handle) => handle !== timer);
				if (!destroyed && generation === songChangeGeneration) {
					registration.callback(event);
				}
			}, songChangeHookDelayMS(registration.delayMS));
			afterSongChangeTimers.push(timer);
		}
	};

	/**
	 * Arms the before-boundary hook for the currently heard song.
	 */
	const armBeforeSongChangeHook = (songKey: string) => {
		beforeSongChangeSongKey = songKey;
		beforeSongChangeFired = new Set<number>();
	};

	/**
	 * Runs the before-boundary hook once playback reaches its delay window.
	 */
	const maybeInvokeBeforeSongChangeHook = () => {
		const registrations = beforeSongChangeRegistry;
		if (
			registrations.length === 0 ||
			!beforeSongChangeSongKey ||
			!lastHeardMetadata ||
			trackDurationMS <= 0 ||
			audioElement.paused
		) {
			return;
		}
		const remainingMS = trackDurationMS - currentTrackPositionMS(audioElement);
		for (const [index, registration] of registrations.entries()) {
			if (beforeSongChangeFired.has(index) || remainingMS > songChangeHookDelayMS(registration.delayMS)) {
				continue;
			}
			beforeSongChangeFired.add(index);
			registration.callback({
				phase: "before",
				songKey: beforeSongChangeSongKey,
				previousSongKey: "",
				metadata: lastHeardMetadata,
			});
		}
	};

	/**
	 * Writes the title and byline presentation values.
	 */
	const renderIdentity = (metadata: PlayerMetadata) => {
		displayPhase = "ready";
		identityTitle = metadataTitle(metadata);
		identityByline = metadataByline(metadata);
		syncPresentation();
	};

	/**
	 * Renders the current heard metadata and identity.
	 */
	const renderNowPlaying = (metadata: PlayerMetadata) => {
		renderIdentity(metadata);
		if (metadataLooksLikeIcyBlock(metadata)) {
			metadataText = formatMetadata(metadata);
			syncPresentation();
		}
	};

	/**
	 * Updates playback timing state when heard metadata changes.
	 */
	const applyMetadataPlayback = (metadata: PlayerMetadata) => {
		const songKey = metadataSongKey(metadata);
		const songChanged = Boolean(songKey) && songKey !== heardSongKey;
		const durationMS = metadataNumber(metadata.DURATION || metadata.duration);

		if (!songChanged) {
			if (durationMS !== null && durationMS > 0) {
				trackDurationMS = durationMS;
			}
			return false;
		}
		const joinSnapshot = streamSession?.snapshot ?? stationPlaying;
		const joinKey = playingSongKey(joinSnapshot?.current);
		const joiningCurrentSong = Boolean(songKey) && Boolean(joinKey) && songKey === joinKey;
		if (durationMS !== null && durationMS > 0) {
			trackDurationMS = durationMS;
		}
		if (joiningCurrentSong && joinSnapshot) {
			heardSongKey = songKey;
			syncLiveJoinPosition(joinSnapshot, streamProfile(joinSnapshot));
			return true;
		}
		heardSongKey = songKey;
		// Skip and EOF both start the next song at 0:00. A carried POSITION is
		// the previous playhead, not the start of this track.
		resetPlayheadClock();
		return true;
	};

	/**
	 * Reports whether an Opus boundary is still buffered ahead.
	 */
	const opusSongChangeStillBuffered = (metadata: PlayerMetadata) => {
		if (!usesAudioTimeline() || startupHoldActive()) {
			return false;
		}
		const songKey = metadataSongKey(metadata);
		if (!songKey || !heardSongKey || songKey === heardSongKey) {
			return false;
		}
		const audio = audioElement;
		if (trackDurationMS > 0) {
			const remainingMS = trackDurationMS - currentTrackPositionMS(audio);
			return remainingMS > OPUS_BOUNDARY_SLACK_MS;
		}
		const bufferedAheadMS = audioBufferAheadMS(audio);
		return bufferedAheadMS > OPUS_BOUNDARY_SLACK_MS;
	};

	/**
	 * Commits metadata as the track currently heard by the user.
	 */
	const commitHeardMetadata = (metadata: PlayerMetadata) => {
		// ICY still buffered from the previous song must not restore its clock, title, or art.
		if (heardMetadataLagsStation(metadata)) {
			onMetadataEnqueue();
			return;
		}
		lastHeardMetadata = metadata;
		currentMetadataSongKey = metadataSongKey(metadata);
		const previousSongKey = heardSongKey;
		const songChanged = applyMetadataPlayback(metadata);
		const displayKey = metadataDisplayKey(metadata);
		const artworkChanged = Boolean(displayKey) && displayKey !== lastArtworkDisplayKey;
		if (artworkChanged) {
			lastArtworkDisplayKey = displayKey;
		}
		if (songChanged) {
			recordBoundaryLag();
			armBeforeSongChangeHook(currentMetadataSongKey);
			if (previousSongKey) {
				const event: PlayerSongChangeEvent = {
					phase: "after",
					songKey: currentMetadataSongKey,
					previousSongKey,
					metadata,
				};
				scheduleAfterSongChangeHook(event);
			}
		}
		const holding = typeof startupHoldPending !== "undefined" && startupHoldPending;
		const lagsStation = heardMetadataLagsStation(metadata);
		if ((songChanged || artworkChanged) && !holding && !lagsStation) {
			displayedArtworkKey = "";
			void fetchPlayingArtworkOnSongChange(metadata);
		}
		if (holding) {
			onMetadataEnqueue();
			return;
		}
		if (!lagsStation) {
			renderNowPlaying(metadata);
		}
		if (pendingStationSongChange && metadataMatchesSong(pendingStationSongChange.current, metadata)) {
			maybeCommitPendingStationSongChange();
		} else if (songChanged) {
			maybeCommitPendingStationSongChange();
		}
		onMetadataEnqueue();
	};

	/**
	 * Commits a deferred Opus boundary once it reaches playback.
	 */
	const maybeCommitPendingOpusBoundary = () => {
		if (!pendingHeardMetadata) {
			return;
		}
		if (opusSongChangeStillBuffered(pendingHeardMetadata)) {
			return;
		}
		const metadata = pendingHeardMetadata;
		pendingHeardMetadata = null;
		commitHeardMetadata(metadata);
	};

	/**
	 * Records decoded buffer depth at a track boundary.
	 */
	const recordBoundaryLag = () => {
		const audio = audioElement;
		boundaryLagMS = audioBufferAheadMS(audio);
	};

	/**
	 * Renders metadata blocks that are buffered ahead of playback.
	 */
	const onMetadataEnqueue = () => {
		if (!icecastMetadataPlayer) {
			return;
		}
		const rows: PlayerStreamMetadataRow[] = [];
		let html = `<th class="time">Update Time&nbsp;</th><th class="metadata-header">Buffered ahead</th>`;
		for (const { metadata, timestampOffset } of icecastMetadataPlayer.metadataQueue || []) {
			const parsed = parseStreamMetadata(metadata);
			if (metadataIsEmpty(parsed)) {
				continue;
			}
			const time = formatStreamClock(timestampOffset);
			const formatted = formatMetadata(parsed);
			rows.push({ time, metadata: formatted });
			html += `<tr><td class="time">${time}</td><td class="metadata"><pre class="metadata">${formatted}</pre></td></tr>`;
		}
		streamMetadataRows = rows;
		streamMetadataQueueEl.innerHTML = html;
		syncPresentation();
	};

	/**
	 * Restores the last known heard identity after reconnecting.
	 */
	const restoreHeardDisplay = () => {
		if (!displayIsTransitional()) {
			return;
		}
		if (lastHeardMetadata) {
			renderNowPlaying(lastHeardMetadata);
			return;
		}
		const bootstrap = metadataFromPlayingSnapshot(streamSession?.snapshot);
		if (bootstrap) {
			renderIdentity(bootstrap);
			return;
		}
		displayPhase = "connecting";
		identityTitle = "Connecting…";
		identityByline = "";
		syncPresentation();
	};

	/**
	 * Processes one metadata update from the stream player.
	 */
	const onMetadata = (metadata: unknown) => {
		metadata = parseStreamMetadata(metadata);
		if (metadataIsEmpty(metadata)) {
			return;
		}
		if (typeof metadata !== "object" || metadata === null) {
			return;
		}
		const normalizedMetadata = metadata as PlayerMetadata;
		if (opusSongChangeStillBuffered(normalizedMetadata)) {
			pendingHeardMetadata = normalizedMetadata;
			onMetadataEnqueue();
			return;
		}
		pendingHeardMetadata = null;
		commitHeardMetadata(normalizedMetadata);
	};

	const elements = (options.elements ?? {}) as PlayerElementBindings;
	const endpoint: HTMLInputElement =
		elements.endpoint ??
		options.endpointElement ??
		(typeof options.endpoint === "string"
			? ({
					addEventListener: () => {},
					removeEventListener: () => {},
					value: options.endpoint,
				} as unknown as HTMLInputElement)
			: null)!;
	const audioElement: HTMLAudioElement = elements.audio ?? options.audioElement!;
	if (!endpoint) {
		throw new TypeError("GoradioPlayer requires an endpoint element or URL");
	}
	if (!audioElement) {
		throw new TypeError("GoradioPlayer requires an audio element");
	}
	let metadataArtworkEl = optionalElement();
	let bufferTimeElement = optionalElement();
	let bylineElement = optionalElement();
	let coverElement = optionalElement();
	let durationElement = optionalElement();
	let elapsedElement = optionalElement();
	let fillElement = optionalElement();
	let lagTimeElement = optionalElement();
	let lagDebugElement = optionalElement();
	let listeningTimeElement = optionalElement();
	let metadataEl = optionalElement();
	let metadataQueueEl = optionalElement();
	let playButton = optionalElement();
	let progressElement = optionalElement();
	let streamMetadataQueueEl = optionalElement();
	let titleElement = optionalElement();

	/**
	 * Refreshes presentation element references after Svelte mounts child bindings.
	 */
	const refreshElementBindings = () => {
		if (elements.artwork) {
			metadataArtworkEl = elements.artwork as PresentationElement;
		}
		if (elements.buffer) {
			bufferTimeElement = elements.buffer as PresentationElement;
		}
		if (elements.byline) {
			bylineElement = elements.byline as PresentationElement;
		}
		if (elements.cover) {
			coverElement = elements.cover as PresentationElement;
		}
		durationElement = (elements.duration as PresentationElement | undefined) ?? optionalElement();
		elapsedElement = (elements.elapsed as PresentationElement | undefined) ?? optionalElement();
		fillElement = (elements.fill as PresentationElement | undefined) ?? optionalElement();
		if (elements.lag) {
			lagTimeElement = elements.lag as PresentationElement;
		}
		if (elements.lagDebug) {
			lagDebugElement = elements.lagDebug as PresentationElement;
		}
		if (elements.listeningTime) {
			listeningTimeElement = elements.listeningTime as PresentationElement;
		}
		if (elements.metadata) {
			metadataEl = elements.metadata as PresentationElement;
		}
		if (elements.metadataQueue) {
			metadataQueueEl = elements.metadataQueue as PresentationElement;
		}
		if (elements.playButton) {
			playButton = elements.playButton as PresentationElement;
		}
		progressElement = (elements.progress as PresentationElement | undefined) ?? optionalElement();
		if (elements.streamMetadataQueue) {
			streamMetadataQueueEl = elements.streamMetadataQueue as PresentationElement;
		}
		if (elements.title) {
			titleElement = elements.title as PresentationElement;
		}
	};
	let listeningStartedAt = 0;
	let totalListeningMS = 0;

	let streamSession: PlayerStreamSession | null = null;
	let startupHoldPending = false;
	let startupHoldSince = 0;
	let startupHoldReleaseInFlight = false;
	let playbackReadyNotified = false;
	let connectionRetryTimer = 0;
	let connectionRetryMS = CONNECTION_RETRY_MIN_MS;
	let suppressConnectionRetry = false;
	let reconnecting = false;
	let libraryRetrySince = 0;
	let oggStallSince = 0;
	let oggLastAudioTime = 0;
	let stopAnimationLoop = () => {};
	let unbindPlayerEvents = () => {};
	let destroyed = false;
	let started = false;
	let boundEventCover: Element | null = null;
	let playingSocket: WebSocket | null = null;
	let playingSocketRetry = 0;
	const stationEventHandlers = new Map<PlayerStationEvent, Set<(snapshot: PlayerSnapshot) => void>>();

	/**
	 * Calls every callback registered for a named station transition.
	 */
	const emitStationEvent = (event: PlayerStationEvent, snapshot: PlayerSnapshot) => {
		const handlers = stationEventHandlers.get(event);
		if (!handlers) {
			return;
		}
		for (const callback of [...handlers]) {
			callback(snapshot);
		}
	};

	/**
	 * Registers a callback for one station transition.
	 */
	const onStationEvent = (event: PlayerStationEvent, callback: (snapshot: PlayerSnapshot) => void) => {
		let handlers = stationEventHandlers.get(event);
		if (!handlers) {
			handlers = new Set();
			stationEventHandlers.set(event, handlers);
		}
		handlers.add(callback);
		return () => {
			handlers.delete(callback);
		};
	};

	/**
	 * Opens the now-playing websocket so a song change updates the UI immediately.
	 */
	const connectPlayingSocket = () => {
		if (destroyed) {
			return;
		}
		const stationId = stationIDFromListen(endpoint.value);
		if (!stationId) {
			return;
		}
		const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
		const url = `${protocol}//${window.location.host}/stations/${encodeURIComponent(stationId)}/ws`;
		const socket = new WebSocket(url);
		playingSocket = socket;
		socket.addEventListener("message", (event) => {
			let snapshot: PlayerSnapshot;
			try {
				snapshot = JSON.parse(String(event.data)) as PlayerSnapshot;
			} catch {
				// Ignore non-JSON frames.
				return;
			}
			applyStationSnapshot(snapshot);
			if (isPlayerStationEvent(snapshot.event)) {
				emitStationEvent(snapshot.event, snapshot);
			}
		});
		socket.addEventListener("close", () => {
			if (playingSocket !== socket || destroyed) {
				return;
			}
			playingSocket = null;
			playingSocketRetry = window.setTimeout(connectPlayingSocket, 2000);
		});
	};

	/**
	 * Closes the now-playing websocket.
	 */
	const stopPlayingSocket = () => {
		window.clearTimeout(playingSocketRetry);
		playingSocketRetry = 0;
		playingSocket?.close();
		playingSocket = null;
	};

	/**
	 * Builds the presentation snapshot consumed by Svelte and custom shells.
	 */
	const presentationSnapshot = (): PlayerPresentation => ({
		title: identityTitle,
		byline: identityByline,
		artworkSrc,
		artworkHidden,
		buffering: bufferingCover,
		elapsed: elapsedLabel,
		duration: durationLabel,
		progressRatio,
		listeningTime: listeningLabel,
		lag: lagLabel,
		buffer: bufferLabel,
		lagDebug: lagDebugText,
		metadataText,
		streamMetadata: streamMetadataRows,
		queue: queueItems,
		extraQueueCount,
	});

	/**
	 * Writes optional DOM bindings and publishes the presentation snapshot.
	 */
	const syncPresentation = () => {
		if (destroyed) {
			return;
		}
		titleElement.textContent = identityTitle;
		bylineElement.textContent = identityByline;
		elapsedElement.textContent = elapsedLabel;
		durationElement.textContent = durationLabel;
		fillElement.style.width = `${Math.min(100, Math.max(0, progressRatio * 100))}%`;
		listeningTimeElement.textContent = listeningLabel;
		lagTimeElement.textContent = lagLabel;
		bufferTimeElement.textContent = bufferLabel;
		lagDebugElement.textContent = lagDebugText;
		metadataEl.innerHTML = metadataText;
		metadataArtworkEl.src = artworkSrc;
		metadataArtworkEl.hidden = artworkHidden;
		coverElement.classList.toggle("is-buffering", bufferingCover);
		playButton.setAttribute("aria-label", audioElement.paused ? "Play" : "Pause");
		options.onPresentation?.(presentationSnapshot());
		syncMediaSession();
	};

	/**
	 * Publishes playback state changes to optional UI callbacks.
	 */
	const notifyPlaybackState = (state: PlayerPlaybackState) => {
		if (destroyed) {
			return;
		}
		options.onPlaybackStateChange?.(state);
		syncMediaSession();
	};

	/**
	 * Starts or stops the audio element from a platform media control.
	 */
	const setPlaybackFromMediaSession = (shouldPlay: boolean) => {
		if (destroyed || startupHoldActive()) {
			return;
		}
		if (shouldPlay) {
			if (!audioElement.paused) {
				return;
			}
			beginStartupHold();
			icecastMetadataPlayer?.play().catch(() => {
				audioElement.play().catch(() => {});
			});
			return;
		}
		if (!audioElement.paused) {
			audioElement.pause();
		}
	};

	/**
	 * Registers play and pause handlers for the platform media notification.
	 */
	const bindMediaSessionActions = () => {
		if (mediaSessionActionsBound || !navigator.mediaSession) {
			return;
		}
		mediaSessionActionsBound = true;
		const actions: Array<["play" | "pause", () => void]> = [
			["play", () => setPlaybackFromMediaSession(true)],
			["pause", () => setPlaybackFromMediaSession(false)],
		];
		for (const [action, handler] of actions) {
			try {
				navigator.mediaSession.setActionHandler(action, handler);
			} catch {
				// This browser does not support the action.
			}
		}
	};

	/**
	 * Tells the browser this page is active media so background playback can continue.
	 */
	const syncMediaSession = () => {
		if (destroyed || !navigator.mediaSession) {
			return;
		}
		// A paused element that has never played is not a media session yet.
		if (audioElement.paused && !playbackReadyNotified) {
			return;
		}
		bindMediaSessionActions();
		const song = stationPlaying?.current;
		const stationName = typeof stationManifest?.display_name === "string" ? stationManifest.display_name : "";
		const showSong = displayPhase === "ready";
		const title = (showSong && identityTitle) || stationName || identityTitle || "goradio";
		const artist = showSong && typeof song?.artist === "string" ? song.artist : "";
		const album = showSong && typeof song?.album === "string" && song.album ? song.album : stationName;
		const artwork = !artworkHidden && artworkSrc ? artworkSrc : "";
		const playbackState: MediaSessionPlaybackState = audioElement.paused ? "paused" : "playing";
		const nextKey = [playbackState, title, artist, album, artwork].join("\0");
		if (nextKey === mediaSessionKey) {
			return;
		}
		mediaSessionKey = nextKey;
		mediaSessionPositionAt = 0;
		navigator.mediaSession.playbackState = playbackState;
		try {
			navigator.mediaSession.metadata = new MediaMetadata({
				title,
				artist,
				album,
				artwork: artwork ? [{ src: artwork }] : [],
			});
		} catch {
			navigator.mediaSession.metadata = new MediaMetadata({ title, artist, album });
		}
	};

	/**
	 * Publishes the heard position to the platform media notification.
	 */
	const syncMediaSessionPosition = (positionMS: number, durationMS: number) => {
		if (!navigator.mediaSession || audioElement.paused || durationMS <= 0) {
			return;
		}
		const now = performance.now();
		if (now - mediaSessionPositionAt < 1000) {
			return;
		}
		mediaSessionPositionAt = now;
		const duration = durationMS / 1000;
		const position = Math.min(duration, Math.max(0, positionMS / 1000));
		try {
			navigator.mediaSession.setPositionState({
				duration,
				playbackRate: 1,
				position,
			});
		} catch {
			// Ignore a position the browser rejects.
		}
	};

	/**
	 * Drops the platform media notification when the player is destroyed.
	 */
	const clearMediaSession = () => {
		if (!navigator.mediaSession) {
			return;
		}
		mediaSessionKey = "";
		navigator.mediaSession.playbackState = "none";
		navigator.mediaSession.metadata = null;
		for (const action of ["play", "pause"] as const) {
			try {
				navigator.mediaSession.setActionHandler(action, null);
			} catch {
				// This browser does not support the action.
			}
		}
	};

	/**
	 * Cancels a pending reconnect attempt.
	 */
	const cancelConnectionRetry = () => {
		if (connectionRetryTimer) {
			cancelTimeout(connectionRetryTimer);
			connectionRetryTimer = 0;
		}
	};

	/**
	 * Resets reconnect backoff and pending retry state.
	 */
	const resetConnectionRetry = () => {
		connectionRetryMS = CONNECTION_RETRY_MIN_MS;
		libraryRetrySince = 0;
		cancelConnectionRetry();
	};

	/**
	 * Stops and detaches the current stream player.
	 */
	const stopIcecastMetadataPlayer = async () => {
		if (!icecastMetadataPlayer) {
			return;
		}
		try {
			await icecastMetadataPlayer.detachAudioElement();
		} catch (error: unknown) {
			// Player may already be detached during a failed reconnect.
		}
		try {
			await icecastMetadataPlayer.stop();
		} catch (error: unknown) {
			// Player may already be stopped after a failed fetch.
		}
	};

	/**
	 * Increases reconnect delay within configured limits.
	 */
	const bumpConnectionRetry = () => {
		connectionRetryMS = Math.min(connectionRetryMS * 2, CONNECTION_RETRY_MAX_MS);
	};

	/**
	 * Displays the current reconnect status to the caller's UI.
	 */
	const showReconnecting = (detail: unknown) => {
		displayPhase = "reconnecting";
		identityTitle = "Reconnecting…";
		identityByline = detail ? String(detail) : "";
		syncPresentation();
		notifyPlaybackState("buffering");
	};

	/**
	 * Fetches and applies the station's current playing snapshot.
	 */
	const resolveStreamSession = async (listenURL: unknown) => {
		stationID = stationIDFromListen(listenURL);
		const playingURL = playingURLFromListen(listenURL);
		const fallback = {
			profile: streamProfile(null),
			snapshot: null,
		};
		if (!playingURL) {
			return fallback;
		}
		try {
			const response = await fetch(playingURL, { cache: "no-store" });
			if (!response.ok) {
				return fallback;
			}
			const snapshot = (await response.json()) as PlayerSnapshot;
			stationPlaying = snapshot;
			const profile = streamProfile(snapshot);
			seedDisplayFromPlaying(snapshot);
			syncLiveJoinPosition(snapshot, profile);
			return {
				snapshot,
				profile,
			};
		} catch (error: unknown) {
			return fallback;
		}
	};

	/**
	 * Fetches and stores the station manifest from `/info`.
	 */
	const fetchStationManifest = async (listenURL: unknown) => {
		const infoURL = stationInfoURLFromListen(listenURL);
		if (!infoURL) {
			stationManifest = null;
			return null;
		}
		try {
			const response = await fetch(infoURL, { cache: "no-store" });
			if (!response.ok) {
				stationManifest = null;
				return null;
			}
			stationManifest = (await response.json()) as PlayerMetadata;
			return stationManifest;
		} catch (error: unknown) {
			stationManifest = null;
			return null;
		}
	};

	/**
	 * Publishes refreshed station data through the caller callback.
	 */
	const notifyStationUpdate = () => {
		if (typeof options.onUpdate !== "function") {
			return;
		}
		options.onUpdate({
			manifest: stationManifest,
			playing: stationPlaying,
			stationID,
			stationName: typeof stationManifest?.display_name === "string" ? stationManifest.display_name : undefined,
		});
	};

	/**
	 * Reports whether startup buffering is holding playback.
	 */
	const startupHoldActive = () => Boolean(streamSession?.profile?.needsStartupHold && startupHoldPending);

	/**
	 * Measures decoded startup data available to begin playback.
	 */
	const startupBufferAheadMS = (audio: HTMLAudioElement) => {
		if (!audio || audio.buffered.length === 0) {
			return 0;
		}
		const start = audio.buffered.start(0);
		const end = audio.buffered.end(audio.buffered.length - 1);
		const aheadMS = Math.max(0, (end - audio.currentTime) * 1000);
		if (!startupHoldPending) {
			return aheadMS;
		}
		// While filling, count total decoded span — html5 may advance
		// currentTime before we can pause, which zeros aheadMS.
		const downloadedMS = Math.max(0, (end - start) * 1000);
		return Math.max(aheadMS, downloadedMS);
	};

	/**
	 * Begins muted startup buffering until the initial live buffer is ready.
	 */
	const beginStartupHold = () => {
		if (!streamSession?.profile?.needsStartupHold) {
			return;
		}
		if (startupHoldPending || startupHoldReleaseInFlight) {
			return;
		}
		startupHoldPending = true;
		startupHoldSince = performance.now();
		audioElement.muted = true;
		pauseHeardClocks();
		notifyPlaybackState("buffering");
		updateStartupHoldUI();
	};

	/**
	 * Seeks html5 playback toward the configured live buffer target.
	 */
	const trimLiveBuffer = () => {
		if (audioElement.paused || reconnecting || startupHoldActive() || audioElement.buffered.length === 0) {
			return;
		}
		const aheadS = audioBufferAheadMS(audioElement) / 1000;
		if (aheadS <= LIVE_BUFFER_TARGET_SECONDS + LIVE_BUFFER_TRIM_HYSTERESIS_SECONDS) {
			return;
		}
		const liveEdge = audioElement.buffered.end(audioElement.buffered.length - 1);
		const targetTime = Math.max(0, liveEdge - LIVE_BUFFER_TARGET_SECONDS);
		if (targetTime > audioElement.currentTime + 0.05) {
			audioElement.currentTime = targetTime;
		}
	};

	/**
	 * Starts audible playback once startup buffering is sufficient.
	 */
	const maybeReleaseStartupHold = () => {
		if (!startupHoldPending || startupHoldReleaseInFlight) {
			return;
		}
		audioElement.muted = true;
		const bufferMS = startupBufferAheadMS(audioElement);
		updateStartupHoldUI();
		const timedOut = startupHoldSince > 0 && performance.now() - startupHoldSince >= startupBufferTimeoutMS;
		if (bufferMS < startupBufferMS && !timedOut) {
			// Paused elements often stop downloading; fill muted instead.
			if (audioElement.paused) {
				audioElement.play().catch(() => {});
			}
			return;
		}
		startupHoldReleaseInFlight = true;
		void (async () => {
			try {
				streamSession = await resolveStreamSession(endpoint.value);
				notifyStationUpdate();
				if (destroyed || !startupHoldPending) {
					return;
				}
				if (audioElement.paused) {
					startupHoldPending = false;
					startupHoldSince = 0;
					audioElement.muted = false;
					updateStartupHoldUI();
					return;
				}
				startupHoldPending = false;
				startupHoldSince = 0;
				if (audioElement.buffered.length > 0) {
					const start = audioElement.buffered.start(0);
					const end = audioElement.buffered.end(audioElement.buffered.length - 1);
					audioElement.currentTime = Math.max(start, end - startupBufferSeconds);
				}
				if (streamSession?.snapshot) {
					syncLiveJoinPosition(streamSession.snapshot, streamSession.profile);
				}
				audioElement.muted = false;
				updateStartupHoldUI();
				renderBootstrapDisplay();
				resumeHeardClocks();
				if (audioElement.paused) {
					await audioElement.play().catch(() => {});
				}
			} finally {
				startupHoldReleaseInFlight = false;
			}
		})();
	};

	/**
	 * Renders the best available initial station identity and artwork.
	 */
	const renderBootstrapDisplay = () => {
		if (lastHeardMetadata) {
			renderNowPlaying(lastHeardMetadata);
		} else {
			const bootstrap = metadataFromPlayingSnapshot(streamSession?.snapshot);
			if (!bootstrap) {
				return false;
			}
			renderIdentity(bootstrap);
		}
		const song = streamSession?.snapshot?.current;
		const art = song?.artwork;
		if (art?.data) {
			showArtworkBytes(art.data, art.mime_type, playingSongKey(song));
		}
		return true;
	};

	/**
	 * Updates buffering state and presentation feedback.
	 */
	const updateStartupHoldUI = () => {
		const holding = startupHoldActive();
		bufferingCover = holding;
		if (!holding) {
			syncPresentation();
			return;
		}
		const bufferS = (startupBufferAheadMS(audioElement) / 1000).toFixed(1);
		displayPhase = "loading";
		if (!renderBootstrapDisplay()) {
			identityTitle = "Loading…";
		}
		identityByline = `Buffering ${bufferS}s / ${startupBufferSeconds}s`;
		syncPresentation();
	};

	/**
	 * Schedules a reconnect after a stream failure.
	 */
	const scheduleConnectionRetry = (detail: unknown) => {
		if (suppressConnectionRetry || reconnecting || connectionRetryTimer) {
			return;
		}
		showReconnecting(detail);
		connectionRetryTimer = scheduleTimeout(async () => {
			connectionRetryTimer = 0;
			reconnecting = true;
			bumpConnectionRetry();
			try {
				await rebuildIcecastMetadataPlayer();
			} finally {
				reconnecting = false;
			}
		}, connectionRetryMS);
	};

	/**
	 * Rebuilds the stream player and refreshes station data.
	 */
	const rebuildIcecastMetadataPlayer = async () => {
		await stopIcecastMetadataPlayer();
		streamSession = await resolveStreamSession(endpoint.value);
		await fetchStationManifest(endpoint.value);
		notifyStationUpdate();
		restoreHeardDisplay();
		getIcecastMetadataPlayer(streamSession.profile.playerOptions);
		try {
			if (streamSession.profile.needsStartupHold) {
				startupHoldPending = true;
				startupHoldSince = performance.now();
				audioElement.muted = true;
			}
			await icecastMetadataPlayer!.play();
			beginStartupHold();
			resetConnectionRetry();
			restoreHeardDisplay();
		} catch (error: unknown) {
			startupHoldPending = false;
			startupHoldSince = 0;
			playbackReadyNotified = false;
			audioElement.muted = false;
			updateStartupHoldUI();
			if (error instanceof DOMException && error.name === "NotAllowedError") {
				displayPhase = "click-to-play";
				identityTitle = "Click to play";
				identityByline = "";
				syncPresentation();
				return;
			}
			scheduleConnectionRetry("Waiting for stream");
		}
	};

	/**
	 * Creates the Icecast metadata player for the active stream.
	 */
	const getIcecastMetadataPlayer = (playerOptions: Record<string, unknown> = { metadataTypes: ["icy"] }) => {
		const bootstrapSnapshot = streamSession?.snapshot;
		const bootstrapDurationMS = trackDurationMS;
		const bootstrapHeardSongKey = heardSongKey;
		const bootstrapMetadataSongKey = currentMetadataSongKey;
		const bootstrapSongEpoch = clientSongEpoch;
		const bootstrapAudioSongStartTime = audioSongStartTime;
		const bootstrapTrackAnchorMS = trackAnchorMS;
		const bootstrapTrackClockStartedAt = trackClockStartedAt;
		startupHoldPending = false;
		startupHoldSince = 0;
		audioElement.muted = false;
		updateStartupHoldUI();
		trackDurationMS = bootstrapDurationMS;
		trackAnchorMS = bootstrapTrackAnchorMS;
		trackClockStartedAt = bootstrapTrackClockStartedAt;
		speakersActive = false;
		boundaryLagMS = 0;
		pendingHeardMetadata = null;
		currentMetadataSongKey = bootstrapMetadataSongKey;
		heardSongKey = bootstrapHeardSongKey;
		audioSongStartTime = bootstrapAudioSongStartTime;
		clientSongEpoch = bootstrapSongEpoch;
		if (bootstrapSnapshot) {
			updateServerSnapshot(bootstrapSnapshot);
		} else {
			serverSnapshot = null;
		}
		icecastMetadataPlayer = new (IcecastMetadataPlayer as unknown as new (...args: unknown[]) => MetadataPlayer)(
			endpoint.value,
			{
				audioElement,
				onMetadata,
				onMetadataEnqueue,
				onPlay: () => {
					resetConnectionRetry();
					if (!startupHoldActive()) {
						restoreHeardDisplay();
					}
				},
				onStop: () => {
					pauseHeardClocks();
				},
				...playerOptions,
				bufferLength: startupBufferSeconds,
				icyDetectionTimeout: 5000,
				retryTimeout: 30,
				retryDelayMin: 0.5,
				retryDelayMax: 2,
				retryDelayRate: 0.1,
				enableLogging: true,
				onRetry: () => {
					if (!libraryRetrySince) {
						libraryRetrySince = performance.now();
					}
					showReconnecting("Retrying connection");
				},
				onRetryTimeout: () => {
					scheduleConnectionRetry("Connection lost");
				},
				onError: (message: unknown) => {
					metadataText = String(message ?? "");
					syncPresentation();
				},
			},
		);
	};

	/**
	 * Stops listener timing clocks while audio is paused.
	 */
	const pauseHeardClocks = () => {
		// Before the listener starts audio, the page-load clock keeps running.
		if (!playbackReadyNotified) {
			return;
		}
		if (trackClockStartedAt > 0) {
			let positionMS = trackAnchorMS + (performance.now() - trackClockStartedAt);
			if (trackDurationMS > 0) {
				positionMS = Math.min(positionMS, trackDurationMS);
			}
			trackAnchorMS = Math.max(0, positionMS);
			trackClockStartedAt = 0;
		}
		if (listeningStartedAt > 0) {
			totalListeningMS += performance.now() - listeningStartedAt;
			listeningStartedAt = 0;
		}
		speakersActive = false;
	};

	/**
	 * Starts listener timing clocks when audio begins playing.
	 */
	const resumeHeardClocks = () => {
		if (speakersActive || audioElement.paused || startupHoldActive()) {
			return;
		}
		speakersActive = true;
		notifyPlaybackState("playing");
		if (!playbackReadyNotified) {
			playbackReadyNotified = true;
			options.onPlaybackReady?.();
		}
		if (trackClockStartedAt > 0) {
			let positionMS = trackAnchorMS + (performance.now() - trackClockStartedAt);
			if (trackDurationMS > 0) {
				positionMS = Math.min(positionMS, trackDurationMS);
			}
			trackAnchorMS = Math.max(0, positionMS);
		}
		trackClockStartedAt = performance.now();
		if (!listeningStartedAt) {
			listeningStartedAt = performance.now();
		}
	};

	/**
	 * Updates progress, timing, buffer, and diagnostic elements.
	 */
	const updatePlaybackDisplay = () => {
		if (destroyed) {
			return;
		}
		// Freeze progress until audible playback starts. HTML5 audio can advance
		// currentTime while muted startup buffering is still filling.
		// Keep the last heard position visible while paused. Hide/reset only
		// before audible playback has started or while startup buffering.
		const showProgress = !startupHoldActive() && (playbackReadyNotified || trackClockStartedAt > 0);
		const positionMS = currentTrackPositionMS(audioElement);
		const durationMS = currentTrackDurationMS(audioElement);
		let listeningMS = totalListeningMS;
		if (listeningStartedAt > 0 && speakersActive) {
			listeningMS += performance.now() - listeningStartedAt;
		}

		const bufferMS = audioBufferAheadMS(audioElement);
		const serverLagMS = streamLagMS(audioElement);
		let serverPositionMS = 0;
		let sameSong = false;
		if (serverSnapshot?.playing && speakersActive) {
			sameSong = serverSnapshot.songKey === currentMetadataSongKey;
			serverPositionMS = extrapolateServerPositionMS(serverSnapshot);
		}

		if (showProgress) {
			elapsedLabel = formatTrackTime(positionMS / 1000);
			durationLabel = formatTrackTime(durationMS / 1000);
			progressRatio = durationMS > 0 ? Math.min(1, positionMS / durationMS) : 0;
		} else {
			elapsedLabel = "--:--";
			durationLabel = durationMS > 0 ? formatTrackTime(durationMS / 1000) : "--:--";
			progressRatio = 0;
		}
		listeningLabel = formatListeningClock(listeningMS / 1000);
		lagLabel = formatLagSeconds(boundaryLagMS);
		bufferLabel = formatLagSeconds(bufferMS);
		lagDebugText = [
			`server ${(serverPositionMS / 1000).toFixed(1)}s`,
			`client ${(positionMS / 1000).toFixed(1)}s`,
			`buffer ${(bufferMS / 1000).toFixed(1)}s`,
			`server lag ${(serverLagMS / 1000).toFixed(1)}s`,
			sameSong ? "same song" : "song mismatch",
			`epochs client=${clientSongEpoch ?? "?"} server=${serverSnapshot?.songEpoch ?? "?"}`,
		].join(" · ");
		updateStartupHoldUI();
		if (showProgress) {
			syncMediaSessionPosition(positionMS, durationMS);
		}
	};

	/**
	 * Reconnects when the element clock freezes with nothing left to play.
	 * A song change moves the on-screen playhead back to 0:00, so the stall
	 * at the real EOF is not near the end of the song now on screen.
	 */
	const maybeRecoverOggStall = () => {
		if (audioElement.paused || reconnecting || connectionRetryTimer || startupHoldActive()) {
			oggStallSince = 0;
			oggLastAudioTime = audioElement.currentTime;
			return;
		}
		const bufferMS = audioBufferAheadMS(audioElement);
		const timeMoved = audioElement.currentTime !== oggLastAudioTime;
		oggLastAudioTime = audioElement.currentTime;
		if (bufferMS > 0 || timeMoved) {
			oggStallSince = 0;
			return;
		}
		if (!oggStallSince) {
			oggStallSince = performance.now();
			return;
		}
		if (performance.now() - oggStallSince >= 4000) {
			oggStallSince = 0;
			scheduleConnectionRetry("Recovering from song boundary stall");
		}
	};

	/**
	 * Runs one playback display and recovery frame.
	 */
	const bindSessionEvents = () => {
		refreshElementBindings();
		if (displayPhase === "connecting" && !identityTitle) {
			identityTitle = "Connecting…";
		}
		syncPresentation();
		unbindPlayerEvents();
		unbindPlayerEvents = bindPlayerEvents({
			audio: audioElement,
			cover: coverElement as unknown as Element,
			endpoint,
			onCoverClick: () => {
				if (startupHoldActive()) {
					return;
				}
				if (audioElement.paused) {
					beginStartupHold();
					icecastMetadataPlayer?.play().catch(() => {
						audioElement.play().catch(() => {});
					});
					return;
				}
				audioElement.pause();
			},
			onEnded: () => {
				pauseHeardClocks();
				if (suppressConnectionRetry || reconnecting || connectionRetryTimer || startupHoldActive()) {
					return;
				}
				// Live streams should not end mid-broadcast. html5 can still fire
				// `ended` after a short buffer; resume before tearing the session down.
				void icecastMetadataPlayer?.play().catch(() => {
					scheduleConnectionRetry("Continuing after track boundary");
				});
			},
			onEndpointChange: async () => {
				suppressConnectionRetry = true;
				cancelConnectionRetry();
				resetConnectionRetry();
				cancelSongChangeHooks();
				clearPendingStationSongChange();
				artworkRequestGeneration++;
				await stopIcecastMetadataPlayer();
				displayedArtworkKey = "";
				startPlayingArtwork(endpoint.value);
				totalListeningMS = 0;
				listeningStartedAt = 0;
				speakersActive = false;
				trackClockStartedAt = 0;
				displayPhase = "connecting";
				identityTitle = "Connecting…";
				identityByline = "";
				metadataText = "";
				streamMetadataRows = [];
				queueItems = [];
				extraQueueCount = 0;
				artworkHidden = true;
				artworkSrc = "";
				bufferingCover = false;
				elapsedLabel = "--:--";
				durationLabel = "--:--";
				progressRatio = 0;
				boundaryLagMS = 0;
				pendingHeardMetadata = null;
				currentMetadataSongKey = "";
				heardSongKey = "";
				lastArtworkDisplayKey = "";
				audioSongStartTime = 0;
				clientSongEpoch = null;
				serverSnapshot = null;
				streamSession = null;
				startupHoldPending = false;
				startupHoldSince = 0;
				playbackReadyNotified = false;
				streamMetadataQueueEl.innerHTML = "";
				metadataQueueEl.replaceChildren();
				if (metadataArtworkURL) {
					URL.revokeObjectURL(metadataArtworkURL);
					metadataArtworkURL = null;
				}
				syncPresentation();
				suppressConnectionRetry = false;
				notifyPlaybackState("buffering");
				await rebuildIcecastMetadataPlayer();
			},
			onLoadedData: () => {
				maybeReleaseStartupHold();
			},
			onPause: () => {
				pauseHeardClocks();
				startupHoldPending = false;
				startupHoldSince = 0;
				startupHoldReleaseInFlight = false;
				audioElement.muted = false;
				updateStartupHoldUI();
				if (!startupHoldActive()) {
					notifyPlaybackState("paused");
				}
			},
			onPlay: () => {
				if (playbackReadyNotified && !speakersActive) {
					beginStartupHold();
				}
			},
			onPlaying: () => {
				if (startupHoldPending) {
					audioElement.muted = true;
					maybeReleaseStartupHold();
					return;
				}
				trimLiveBuffer();
				resumeHeardClocks();
			},
			onProgress: () => {
				maybeReleaseStartupHold();
			},
			onWaiting: () => {
				if (startupHoldPending) {
					return;
				}
				if (speakersActive) {
					notifyPlaybackState("buffering");
				}
				pauseHeardClocks();
			},
		});
		boundEventCover = coverElement as unknown as Element;
	};

	const maybeRebindEvents = () => {
		refreshElementBindings();
		if (elements.cover && elements.cover !== boundEventCover) {
			bindSessionEvents();
		}
	};

	const tick = () => {
		if (destroyed) {
			return;
		}
		maybeRebindEvents();
		maybeCommitPendingOpusBoundary();
		maybeCommitPendingStationSongChange();
		updatePlaybackDisplay();
		maybeInvokeBeforeSongChangeHook();
		if (!startupHoldPending) {
			trimLiveBuffer();
		}
		maybeReleaseStartupHold();
		maybeRecoverOggStall();
		if (
			libraryRetrySince > 0 &&
			performance.now() - libraryRetrySince >= LIBRARY_RETRY_REBUILD_MS &&
			!reconnecting &&
			!connectionRetryTimer
		) {
			libraryRetrySince = 0;
			scheduleConnectionRetry("Still waiting for stream");
		}
	};

	/**
	 * Binds presentation elements and begins stream playback.
	 *
	 * Callers that supply DOM bindings after construction must invoke this once
	 * their elements are mounted.
	 */
	const start = () => {
		if (destroyed || started) {
			return;
		}
		started = true;
		bindSessionEvents();
		startPlayingArtwork(endpoint.value);
		connectPlayingSocket();
		void rebuildIcecastMetadataPlayer();
	};

	const playerAPI = {
		get manifest() {
			return stationManifest;
		},
		get playing() {
			return stationPlaying;
		},
		get stationID() {
			return stationID;
		},
		onBeforeSongChange: (callback: PlayerSongChangeCallback, delayMS = 0) =>
			registerSongChangeCallback(beforeSongChangeRegistry, callback, delayMS),
		onSongChange: (callback: PlayerSongChangeCallback, delayMS = 0) =>
			registerSongChangeCallback(songChangeRegistry, callback, delayMS),
		onAfterSongChange: (callback: PlayerSongChangeCallback, delayMS = 0) =>
			registerSongChangeCallback(afterSongChangeRegistry, callback, delayMS),
		on: onStationEvent,
		applySnapshot: (snapshot: PlayerSnapshot) => {
			applyStationSnapshot(snapshot);
		},
		holdPlayhead: () => {
			playheadHeld = true;
			resetPlayheadClock();
			syncPresentation();
		},
		resetPlayhead: () => {
			playheadHeld = false;
			resetPlayheadClock();
			syncPresentation();
		},
		refetch: async () => {
			// Refresh both public station endpoints without rebuilding audio.
			const listenURL = endpoint.value;
			await resolveStreamSession(listenURL);
			await fetchStationManifest(listenURL);
			notifyStationUpdate();
			return {
				manifest: stationManifest,
				playing: stationPlaying,
				stationID,
				stationName:
					typeof stationManifest?.display_name === "string" ? stationManifest.display_name : undefined,
			};
		},
		start,
		destroy: () => {
			if (destroyed) {
				return;
			}
			destroyed = true;
			stationEventHandlers.clear();
			clearMediaSession();
			stopPlayingSocket();
			cancelSongChangeHooks();
			clearPendingStationSongChange();
			artworkRequestGeneration++;
			started = false;
			cancelConnectionRetry();
			stopAnimationLoop();
			unbindPlayerEvents();
			pauseHeardClocks();
			audioElement.pause();
			audioElement.removeAttribute("src");
			audioElement.load();
			void stopIcecastMetadataPlayer().then(() => {
				icecastMetadataPlayer = null;
			});
			if (metadataArtworkURL) {
				URL.revokeObjectURL(metadataArtworkURL);
				metadataArtworkURL = null;
			}
			if (window.debugStreamLag) {
				delete window.debugStreamLag;
			}
		},
	};

	window.debugStreamLag = () => ({
		audio: {
			paused: audioElement.paused,
			readyState: audioElement.readyState,
			currentTime: audioElement.currentTime,
			bufferAheadMS: audioBufferAheadMS(audioElement),
			buffered: [...Array(audioElement.buffered.length)].map((_: unknown, i: number) => [
				audioElement.buffered.start(i),
				audioElement.buffered.end(i),
			]),
		},
		client: {
			positionMS: currentTrackPositionMS(audioElement),
			durationMS: trackDurationMS,
			songKey: currentMetadataSongKey,
			songEpoch: clientSongEpoch,
			boundaryLagMS,
		},
		server: serverSnapshot && {
			positionMS: extrapolateServerPositionMS(serverSnapshot),
			snapshotPositionMS: serverSnapshot.positionMS,
			songKey: serverSnapshot.songKey,
			songEpoch: serverSnapshot.songEpoch,
			playing: serverSnapshot.playing,
		},
		player: icecastMetadataPlayer,
		streamSession,
	});
	stopAnimationLoop = startAnimationLoop(tick);

	return playerAPI;
}
