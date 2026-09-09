import { parseBuffer, selectCover, VorbisPictureToken } from "./vendor/music-metadata.js";
import {
	artKey,
	artSrc,
	bytesKey,
	formatMS,
	renderNext,
	setCover,
	trackKey,
} from "./now_playing-common.js";

const tagByteLimit = 256 * 1024;
const opusHeadBytes = [0x4f, 0x70, 0x75, 0x73, 0x48, 0x65, 0x61, 0x64];
const lagSkipMS = 60 * 1000;
const lagSkipCooldownMS = 8 * 1000;

export function createNowPlayingRuntime({
	elements,
	listenURL,
	infoURL,
	playingURL = "",
	refreshOnSongChange = false,
}) {
	const {
		coverEl,
		playBtn,
		player,
		titleEl,
		bylineEl,
		elapsedEl,
		durationEl,
		fillEl,
		nextEl,
	} = elements;

	let snap = null;
	let liveSnap = null;
	let playingFetch = 0;
	let wantPlay = true;
	let clockPos = 0;
	let clockWall = 0;
	let clockFrozen = true;
	let songEpoch = -1;
	let streamMime = "audio/ogg";
	let isOpus = true;
	let hasStreamTags = false;
	let streamClockSynced = false;
	let streamTags = { title: "", artist: "", album: "" };
	let tagBytes = new Uint8Array(0);
	let parseQueued = false;
	let coverObjectURL = "";
	let coverKey = "";
	let lastQueueSig = "";
	let stationArtwork = null;
	let ice = null;
	let streamDurationMS = 0;
	let catchingUp = false;
	let lastSkipAt = 0;
	let pendingIdentity = null;

	function snapTime(item) {
		if (!item) {
			return NaN;
		}
		if (item.started_at) {
			const started = Date.parse(item.started_at);
			if (Number.isFinite(started)) {
				return started;
			}
		}
		const server = Date.parse(item.server_time);
		const pos = item.current && item.current.duration && item.current.duration.position_ms;
		if (Number.isFinite(server) && pos != null) {
			return server - pos;
		}
		return server;
	}

	function displayedPositionMS() {
		if (clockFrozen) {
			return clockPos;
		}
		return clockPos + (Date.now() - clockWall);
	}

	function encoderPositionMS() {
		if (!snap || !snap.current || !snap.current.duration) {
			return null;
		}
		const duration = snap.current.duration;
		const total = duration.total_ms || 0;
		let position = duration.position_ms || 0;
		if (snap.playing) {
			const origin = snapTime(snap);
			if (Number.isFinite(origin)) {
				position = Date.now() - origin;
			}
		}
		position = Math.max(0, position);
		if (total > 0 && position > total) {
			position = total;
		}
		return { position, total };
	}

	function stationPositionMS() {
		if (hasStreamTags) {
			const total = streamDurationMS || 0;
			let position = displayedPositionMS();
			position = Math.max(0, position);
			if (total > 0 && position > total) {
				position = total;
			}
			return { position, total };
		}
		return encoderPositionMS() || { position: 0, total: 0 };
	}

	function heardMatchesServer() {
		const current = snap && snap.current;
		if (!current || !hasStreamTags) {
			return !hasStreamTags;
		}
		const title = (current.title || "").trim();
		const artist = (current.artist || "").trim();
		if (streamTags.title && title && streamTags.title !== title) {
			return false;
		}
		if (streamTags.artist && artist && streamTags.artist !== artist) {
			return false;
		}
		return true;
	}

	function serverLagMS() {
		const enc = encoderPositionMS();
		if (!enc || !hasStreamTags) {
			return 0;
		}
		const heard = displayedPositionMS();
		if (heardMatchesServer()) {
			return enc.position - heard;
		}
		const remaining = Math.max(0, (streamDurationMS || 0) - heard);
		return remaining + enc.position;
	}

	function remainingHeardMS() {
		if (!hasStreamTags || streamDurationMS <= 0) {
			return 0;
		}
		return Math.max(0, streamDurationMS - displayedPositionMS());
	}

	function freezeClock() {
		if (clockFrozen) {
			return;
		}
		clockPos = displayedPositionMS();
		clockFrozen = true;
	}

	function unfreezeClock() {
		if (!clockFrozen) {
			return;
		}
		clockWall = Date.now();
		clockFrozen = false;
	}

	function syncClockToStation() {
		clockPos = stationPositionMS().position;
		clockWall = Date.now();
	}

	function paintClock() {
		const { position, total } = stationPositionMS();
		elapsedEl.textContent = formatMS(position);
		durationEl.textContent = formatMS(total);
		fillEl.style.width = (total > 0 ? (position / total) * 100 : 0) + "%";
	}

	function playingTotalMS() {
		const duration = snap && snap.current && snap.current.duration;
		const total = duration && duration.total_ms;
		return Number.isFinite(total) && total > 0 ? total : 0;
	}

	function audibleDurationMS(streamMS) {
		const playing = playingTotalMS();
		if (playing > 0) {
			return playing;
		}
		return Number.isFinite(streamMS) && streamMS > 0 ? streamMS : 0;
	}

	function applyAudibleDuration(streamMS) {
		const total = audibleDurationMS(streamMS);
		if (total > 0 && total !== streamDurationMS) {
			streamDurationMS = total;
			return true;
		}
		return false;
	}

	function renderNowPlaying() {
		const current = snap && snap.current;
		const title = hasStreamTags ? streamTags.title : ((current && current.title) || "");
		const artist = hasStreamTags ? streamTags.artist : ((current && current.artist) || "");
		const album = hasStreamTags ? streamTags.album : ((current && current.album) || "");
		if (coverObjectURL) {
			setCover(coverEl, coverObjectURL, title, coverKey, playBtn);
		} else if (!isOpus) {
			const art = artSrc(current) ? current : (stationArtwork ? { artwork: stationArtwork } : null);
			setCover(coverEl, artSrc(art), title, artKey(art) || "id3-empty", playBtn);
		} else {
			setCover(coverEl, "", title, "opus-empty", playBtn);
		}
		titleEl.textContent = title || "Nothing playing";
		bylineEl.textContent = [artist, album].filter(Boolean).join(" — ");
	}

	function applySnapshot(nextSnap) {
		lastQueueSig = renderNext(nextEl, nextSnap && nextSnap.queue ? nextSnap.queue.next : [], lastQueueSig);
		if (!hasStreamTags) {
			const newSong = !snap || nextSnap.song_epoch !== songEpoch ||
				trackKey(nextSnap.current) !== trackKey(snap.current);
			songEpoch = nextSnap.song_epoch;
			snap = nextSnap;
			if (newSong) {
				syncClockToStation();
			}
		} else {
			snap = nextSnap;
		}
		applyAudibleDuration(streamDurationMS);
		renderNowPlaying();
		paintClock();
		maybeCatchUp();
	}

	async function refreshQueue() {
		if (!playingURL) {
			return;
		}
		const gen = ++playingFetch;
		try {
			const res = await fetch(playingURL, { cache: "no-store" });
			if (!res.ok) {
				throw new Error("playing " + res.status);
			}
			const parsed = await res.json();
			if (gen === playingFetch) {
				liveSnap = parsed;
				applySnapshot(parsed);
			}
		} catch (err) {
			if (gen === playingFetch) {
				console.error("now playing snapshot", err);
			}
		}
	}

	function receiveSnapshot(parsed) {
		liveSnap = parsed;
		if (wantPlay) {
			applySnapshot(parsed);
		}
	}

	function syncPlayButton() {
		const playing = ice && (ice.state === "playing" || ice.state === "loading" || ice.state === "retrying");
		const paused = !playing && player.paused;
		playBtn.hidden = !paused;
		playBtn.setAttribute("aria-label", paused ? "Play" : "Pause");
	}

	function setStreamCover(pic) {
		const nextKey = pic && pic.data
			? "stream:" + (pic.format || "") + ":" + bytesKey(pic.data)
			: "";
		if (nextKey === coverKey) {
			return false;
		}
		coverKey = nextKey;
		if (coverObjectURL) {
			URL.revokeObjectURL(coverObjectURL);
			coverObjectURL = "";
		}
		if (pic && pic.data) {
			coverObjectURL = URL.createObjectURL(new Blob([pic.data], {
				type: pic.format || "image/jpeg",
			}));
		}
		return true;
	}

	function resetTagBuffer() {
		tagBytes = new Uint8Array(0);
	}

	function indexOfBytes(hay, needle) {
		if (!hay || !needle || hay.length < needle.length) {
			return -1;
		}
		outer: for (let i = 0; i <= hay.length - needle.length; i++) {
			for (let j = 0; j < needle.length; j++) {
				if (hay[i + j] !== needle[j]) {
					continue outer;
				}
			}
			return i;
		}
		return -1;
	}

	function appendTagBytes(chunk) {
		if (!chunk || !chunk.length) {
			return;
		}
		const opusHeadAt = indexOfBytes(chunk, opusHeadBytes);
		const id3At = indexOfBytes(chunk, [0x49, 0x44, 0x33]);
		let start = 0;
		if (opusHeadAt >= 0) {
			resetTagBuffer();
			start = opusHeadAt;
		} else if (!isOpus && id3At >= 0) {
			resetTagBuffer();
			start = id3At;
		}
		if (start > 0) {
			chunk = chunk.subarray(start);
		}
		if (tagBytes.length >= tagByteLimit) {
			return;
		}
		const take = Math.min(chunk.length, tagByteLimit - tagBytes.length);
		const next = new Uint8Array(tagBytes.length + take);
		next.set(tagBytes);
		next.set(chunk.subarray(0, take), tagBytes.length);
		tagBytes = next;
		if (!parseQueued) {
			parseQueued = true;
			window.setTimeout(parseStreamTags, 150);
		}
	}

	async function parseStreamTags() {
		parseQueued = false;
		if (tagBytes.length < 64) {
			return;
		}
		try {
			const parsed = await parseBuffer(tagBytes, { mimeType: streamMime }, { duration: false });
			applyParsedTags(parsed);
		} catch {
			// Incomplete headers until the next ID3 tag arrives.
		}
	}

	function numberMS(value) {
		if (value == null) {
			return null;
		}
		if (Array.isArray(value)) {
			return numberMS(value[0]);
		}
		if (typeof value === "object") {
			const nested = value.text != null ? value.text : value.value;
			return nested != null && nested !== value ? numberMS(nested) : null;
		}
		const ms = Number(String(value).split("/")[0]);
		return Number.isFinite(ms) && ms >= 0 ? Math.round(ms) : null;
	}

	function durationMSFromMeta(meta) {
		if (!meta) {
			return 0;
		}
		const firstVal = (value) => Array.isArray(value) ? value[0] : value;
		const ms = Number(firstVal(meta.DURATION_MS || meta.duration_ms || meta.TLEN || meta.tlen));
		if (Number.isFinite(ms) && ms > 0) {
			return Math.round(ms);
		}
		const sec = Number(firstVal(meta.DURATION || meta.duration));
		return Number.isFinite(sec) && sec > 0 ? Math.round(sec * 1000) : 0;
	}

	function positionMSFromMeta(meta) {
		if (!meta) {
			return null;
		}
		const firstVal = (value) => Array.isArray(value) ? value[0] : value;
		const ms = Number(firstVal(meta.POSITION_MS || meta.position_ms));
		return Number.isFinite(ms) && ms >= 0 ? Math.round(ms) : null;
	}

	function durationMSFromParsed(parsed) {
		if (!parsed) {
			return 0;
		}
		let durationMS = 0;
		let tlenMS = 0;
		let durationSecMS = 0;
		for (const frames of Object.values(parsed.native || {})) {
			for (const frame of frames || []) {
				const id = String(frame.id || "").toUpperCase();
				const value = frame.value;
				const description = String((value && value.description) || frame.description || "").toUpperCase();
				if (id === "DURATION_MS" || (id === "TXXX" && description === "DURATION_MS")) {
					durationMS = numberMS(value) || durationMS;
				}
				if (id === "TLEN") {
					tlenMS = numberMS(value) || tlenMS;
				}
				if (id === "DURATION") {
					const sec = numberMS(value);
					durationSecMS = sec ? Math.round(sec * 1000) : durationSecMS;
				}
			}
		}
		return durationMS || tlenMS || durationSecMS;
	}

	function positionMSFromParsed(parsed) {
		if (!parsed) {
			return null;
		}
		for (const frames of Object.values(parsed.native || {})) {
			for (const frame of frames || []) {
				const id = String(frame.id || "").toUpperCase();
				const value = frame.value;
				const description = String((value && value.description) || frame.description || "").toUpperCase();
				if ((id === "TXXX" && description === "POSITION_MS") || id === "POSITION_MS") {
					const ms = numberMS(value);
					if (ms != null) {
						return ms;
					}
				}
			}
		}
		return null;
	}

	function applyParsedTags(parsed) {
		if (!wantPlay || !parsed || !parsed.common) {
			return;
		}
		applyIdentity({
			title: parsed.common.title || "",
			artist: parsed.common.artist || "",
			album: parsed.common.album || "",
			cover: selectCover(parsed.common.picture),
			durationMS: durationMSFromParsed(parsed),
			positionMS: positionMSFromParsed(parsed),
		});
	}

	function applyIcecastMetadata(meta) {
		if (!wantPlay || !meta) {
			return;
		}
		let cover = null;
		if (meta.METADATA_BLOCK_PICTURE) {
			try {
				cover = VorbisPictureToken.fromBase64(String(meta.METADATA_BLOCK_PICTURE).split(";")[0]);
			} catch {
				cover = null;
			}
		}
		let title = meta.TITLE || meta.title || "";
		let artist = meta.ARTIST || meta.artist || "";
		const album = meta.ALBUM || meta.album || "";
		const streamTitle = meta.StreamTitle || "";
		if (!title && streamTitle) {
			const parts = String(streamTitle).split(" - ");
			if (parts.length >= 2) {
				artist = artist || parts.shift();
				title = parts.join(" - ");
			} else {
				title = streamTitle;
			}
		}
		applyIdentity({
			title,
			artist,
			album,
			cover,
			durationMS: durationMSFromMeta(meta),
			positionMS: positionMSFromMeta(meta),
		});
	}

	function applyIdentity(identity) {
		const title = identity.title || "";
		const artist = identity.artist || "";
		const first = !hasStreamTags && !pendingIdentity && !!(title || artist || identity.album);
		const against = pendingIdentity || streamTags;
		const songChanged = hasStreamTags && (
			(title && title !== against.title) ||
			(artist && artist !== against.artist)
		);
		if (pendingIdentity) {
			const samePending = (!title || title === pendingIdentity.title) &&
				(!artist || artist === pendingIdentity.artist);
			if (samePending || songChanged) {
				pendingIdentity = mergeIdentity(pendingIdentity, identity);
				return;
			}
		}
		// New headers often arrive before the previous song's last pages
		// finish playing. Keep the current identity until the heard clock
		// reaches DURATION_MS, then commit. Skip the hold on catch-up or
		// when remaining is missing/implausible.
		if (songChanged && !catchingUp) {
			const remain = remainingHeardMS();
			if (remain > 80 && remain <= 30000) {
				pendingIdentity = identity;
				return;
			}
		}
		commitIdentity(identity, first, songChanged);
	}

	function mergeIdentity(base, next) {
		return {
			title: next.title || base.title,
			artist: next.artist || base.artist,
			album: next.album || base.album,
			cover: (next.cover && next.cover.data) ? next.cover : base.cover,
			durationMS: next.durationMS > 0 ? next.durationMS : base.durationMS,
			positionMS: next.positionMS != null ? next.positionMS : base.positionMS,
		};
	}

	function maybeFlushPending() {
		if (!pendingIdentity || catchingUp) {
			return;
		}
		if (remainingHeardMS() <= 0) {
			flushPendingIdentity();
		}
	}

	function flushPendingIdentity() {
		if (!pendingIdentity) {
			return;
		}
		const next = pendingIdentity;
		pendingIdentity = null;
		commitIdentity(next, false, true);
	}

	function commitIdentity({ title, artist, album, cover, durationMS, positionMS }, first, songChanged) {
		const nextTitle = title || streamTags.title;
		const nextArtist = artist || streamTags.artist;
		const nextAlbum = album || streamTags.album;
		let changed = false;
		if (title || artist || album) {
			hasStreamTags = true;
			if (streamTags.title !== nextTitle || streamTags.artist !== nextArtist || streamTags.album !== nextAlbum) {
				streamTags = { title: nextTitle, artist: nextArtist, album: nextAlbum };
				changed = true;
			}
		}
		if (first || songChanged) {
			if (positionMS != null && positionMS >= 0) {
				clockPos = positionMS;
				streamClockSynced = true;
			} else {
				clockPos = 0;
				streamClockSynced = false;
			}
			clockWall = Date.now();
			if (wantPlay && icePlaying()) {
				clockFrozen = false;
			}
			setStreamCover(null);
			changed = true;
			if (refreshOnSongChange) {
				refreshQueue();
			}
		} else if (positionMS != null && positionMS >= 0 && !streamClockSynced) {
			clockPos = positionMS;
			clockWall = Date.now();
			streamClockSynced = true;
			changed = true;
		}
		if (applyAudibleDuration(durationMS)) {
			changed = true;
		}
		if (cover && cover.data) {
			changed = setStreamCover(cover) || changed;
		}
		if (changed) {
			renderNowPlaying();
			paintClock();
		}
	}

	function icePlaying() {
		const state = ice && ice.state;
		return state === "playing" || state === "loading" || state === "retrying";
	}

	function isIgnorableStreamError(message, err) {
		const name = err && err.name;
		const text = [message, err && err.message, err].map((part) => String(part || "")).join(" ");
		if (name === "AbortError") {
			return true;
		}
		return /abort|NetworkError|Failed to fetch|Load failed/i.test(text);
	}

	function maybeCatchUp() {
		if (!wantPlay || clockFrozen || catchingUp || !icePlaying()) {
			return;
		}
		if (Date.now() - lastSkipAt < lagSkipCooldownMS) {
			return;
		}
		if (serverLagMS() < lagSkipMS) {
			return;
		}
		catchUpToServer();
	}

	function catchUpToServer() {
		catchingUp = true;
		lastSkipAt = Date.now();
		if (ice) {
			ice.stop();
			ice = null;
		}
		resetTagBuffer();
		hasStreamTags = false;
		streamClockSynced = false;
		pendingIdentity = null;
		setStreamCover(null);
		if (liveSnap) {
			applySnapshot(liveSnap);
		}
		startAudio();
	}

	function ensureIcecastPlayer() {
		if (ice) {
			return ice;
		}
		const IcecastMetadataPlayer = window.IcecastMetadataPlayer;
		if (typeof IcecastMetadataPlayer !== "function") {
			throw new Error("IcecastMetadataPlayer failed to load");
		}
		ice = new IcecastMetadataPlayer(listenURL, {
			audioElement: player,
			metadataTypes: isOpus ? ["ogg"] : [],
			icyDetectionTimeout: 0,
			playbackMethod: isOpus ? "html5" : "mediasource",
			enableCodecUpdate: true,
			onMetadata: applyIcecastMetadata,
			onStream: (data) => {
				let chunk = data && (data.stream || data);
				if (chunk instanceof ArrayBuffer) {
					chunk = new Uint8Array(chunk);
				} else if (chunk && !(chunk instanceof Uint8Array) && ArrayBuffer.isView(chunk)) {
					chunk = new Uint8Array(chunk.buffer, chunk.byteOffset, chunk.byteLength);
				}
				appendTagBytes(chunk);
			},
			onPlay: () => {
				catchingUp = false;
				unfreezeClock();
				syncPlayButton();
			},
			onStop: () => {
				syncPlayButton();
				if (!wantPlay) {
					freezeClock();
				}
			},
			onError: (message, err) => {
				if (isIgnorableStreamError(message, err)) {
					return;
				}
				console.error("stream", message, err || "");
			},
		});
		return ice;
	}

	function startAudio() {
		wantPlay = true;
		if (!hasStreamTags) {
			syncClockToStation();
		}
		ensureIcecastPlayer().play().then(syncPlayButton).catch(() => {
			catchingUp = false;
			syncPlayButton();
		});
	}

	function toggleAudio() {
		if (icePlaying()) {
			wantPlay = false;
			if (ice) {
				ice.stop();
			} else {
				player.pause();
			}
			freezeClock();
			syncPlayButton();
			return;
		}
		wantPlay = true;
		if (liveSnap) {
			applySnapshot(liveSnap);
		}
		startAudio();
	}

	function tick() {
		paintClock();
		maybeCatchUp();
		maybeFlushPending();
		requestAnimationFrame(tick);
	}

	function setInfo(info) {
		const name = String(info && info.audio_stream && info.audio_stream.format || "").toUpperCase();
		streamMime = name === "MP3" ? "audio/mpeg" : name === "AAC" ? "audio/aac" : "audio/ogg";
		isOpus = name !== "MP3" && name !== "AAC";
		stationArtwork = info && info.artwork && info.artwork.data ? info.artwork : null;
	}

	coverEl.addEventListener("click", toggleAudio);
	player.addEventListener("play", () => {
		unfreezeClock();
		syncPlayButton();
	});
	player.addEventListener("pause", () => {
		if (!wantPlay) {
			freezeClock();
		}
		syncPlayButton();
	});

	return {
		applySnapshot,
		receiveSnapshot,
		refreshQueue,
		setInfo,
		startAudio,
		tick,
	};
}
