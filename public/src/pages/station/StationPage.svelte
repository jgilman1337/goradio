<script lang="ts">
	import { onMount } from "svelte";

	import SiteFrame from "@/components/site/SiteFrame.svelte";
	import { artworkSource, formatTrackTime } from "@/core/player/utils";

	/** One encoded mount from GET /stations/{id}/info. */
	type AudioStream = {
		name?: string;
		display_name?: string;
		default?: boolean;
		format?: string;
		bitrate?: string | number;
		sample_rate?: string | number;
	};

	/** Station manifest fields rendered on this page. */
	type StationInfo = {
		id?: string;
		display_name?: string;
		description?: string;
		genre?: string;
		artwork?: unknown;
		audio_streams?: Record<string, AudioStream>;
	};

	/** Song fields used by the now-playing row. */
	type PlayingSong = {
		title?: string;
		artist?: string;
		album?: string;
		filename?: string;
		artwork?: unknown;
		duration?: number;
	};

	/** Now-playing snapshot from GET /stations/{id}/playing. */
	type PlayingSnapshot = {
		playing?: boolean;
		listeners?: number;
		position?: number | null;
		duration?: number | null;
		current?: PlayingSong | null;
	};

	/** One mount, ready to render with its listen URL. */
	type StreamRow = {
		name: string;
		label: string;
		format: string;
		bitrate: string;
		sampleRate: string;
		isDefault: boolean;
		listenURL: string;
	};

	/** Station id taken from /stations/{id}. */
	const stationID = stationIDFromLocation();

	/** Loaded station, once /info succeeds. */
	let station = $state<StationInfo | null>(null);

	/** True until the info request settles. */
	let loading = $state(true);

	/** Set when the station cannot be loaded. */
	let failed = $state(false);

	/** Listener-facing station name. */
	const stationName = $derived(station?.display_name || station?.id || stationID);

	/** Cover image data URL from the station manifest. */
	const artworkURL = $derived(artworkSource(station?.artwork));

	/** Mounts, with the default listen stream first. */
	const streams = $derived(streamRows(stationID, station?.audio_streams));

	/** Listen URL used when a client omits ?stream=. */
	const listenURL = $derived(streams.find((stream) => stream.isDefault)?.listenURL ?? listenURLFor(stationID, ""));

	/** Web player for this station. */
	const playerURL = `/stations/${encodeURIComponent(stationID)}/player/`;

	/** Song currently on the station playhead. */
	let currentSong = $state<PlayingSong | null>(null);

	/** True after the now-playing request settles. */
	let playingKnown = $state(false);

	/** True when the snapshot says the playhead is advancing. */
	let isPlaying = $state(false);

	/** Elapsed time from the snapshot, in milliseconds. */
	let elapsedMS = $state(0);

	/** Song length from the snapshot, in milliseconds. */
	let durationMS = $state(0);

	/** Listener count from the snapshot. */
	let listeners = $state(0);

	/** Cover for the current song, falling back to the station artwork. */
	const songArt = $derived(artworkSource(currentSong?.artwork) || artworkURL);

	/** Title of the current song. */
	const songTitle = $derived(currentSong?.title || currentSong?.filename || "");

	/** Artist of the current song. */
	const songArtist = $derived(currentSong?.artist?.trim() || "");

	/** Album of the current song. */
	const songAlbum = $derived(currentSong?.album?.trim() || "");

	/** Elapsed time as MM:SS. */
	const elapsedLabel = $derived(formatTrackTime(elapsedMS / 1000));

	/** Total song length as MM:SS. Empty when the duration is unknown. */
	const durationLabel = $derived(durationMS > 0 ? formatTrackTime(durationMS / 1000) : "");

	/** Listener count, with a singular label for one listener. */
	const listenerLabel = $derived(`${listeners} ${listeners === 1 ? "listener" : "listeners"}`);

	/** Load the station manifest and one now-playing snapshot. */
	onMount(() => {
		let cancelled = false;

		const finish = () => {
			if (!cancelled) {
				loading = false;
			}
		};

		if (stationID === "") {
			failed = true;
			loading = false;
			return;
		}

		const encodedID = encodeURIComponent(stationID);
		loadPlaying(encodedID, () => cancelled);

		void fetch(`/stations/${encodedID}/info`, {
			headers: { Accept: "application/json" },
			cache: "no-store",
		})
			.then((response) => {
				if (!response.ok) {
					throw new Error(`station info returned ${response.status}`);
				}
				return response.json() as Promise<StationInfo>;
			})
			.then((body) => {
				if (!cancelled) {
					station = body;
				}
			})
			.catch(() => {
				if (!cancelled) {
					failed = true;
				}
			})
			.then(finish);

		return () => {
			cancelled = true;
		};
	});

	/** Load one now-playing snapshot. The row does not follow later changes. */
	function loadPlaying(encodedID: string, isCancelled: () => boolean) {
		void fetch(`/stations/${encodedID}/playing`, {
			headers: { Accept: "application/json" },
			cache: "no-store",
		})
			.then((response) => {
				if (!response.ok) {
					throw new Error(`now playing returned ${response.status}`);
				}
				return response.json() as Promise<PlayingSnapshot>;
			})
			.then((body) => {
				if (isCancelled()) {
					return;
				}
				currentSong = body.current ?? null;
				const positionMS = typeof body.position === "number" && body.position >= 0 ? body.position : 0;
				const songDuration = typeof body.current?.duration === "number" ? body.current.duration : 0;
				const snapshotDuration =
					typeof body.duration === "number" && body.duration > 0 ? body.duration : Math.max(0, songDuration);
				isPlaying = body.playing === true && currentSong !== null;
				elapsedMS = snapshotDuration > 0 ? Math.min(positionMS, snapshotDuration) : positionMS;
				durationMS = snapshotDuration;
				listeners = typeof body.listeners === "number" && body.listeners > 0 ? body.listeners : 0;
				playingKnown = true;
			})
			.catch(() => {
				if (!isCancelled()) {
					playingKnown = true;
				}
			});
	}

	/** Read the station id from /stations/{id}. */
	function stationIDFromLocation() {
		const parts = window.location.pathname.split("/").filter(Boolean);
		if (parts[0] !== "stations" || !parts[1]) {
			return "";
		}
		return decodeURIComponent(parts[1]);
	}

	/** Absolute listen URL for one mount. An empty name is the default stream. */
	function listenURLFor(id: string, streamName: string) {
		const url = new URL(`/stations/${encodeURIComponent(id)}/listen`, window.location.origin);
		if (streamName !== "") {
			url.searchParams.set("stream", streamName);
		}
		return url.toString();
	}

	/** Turn the audio_streams map into display rows. */
	function streamRows(id: string, audioStreams: Record<string, AudioStream> | undefined) {
		const rows = Object.entries(audioStreams ?? {}).map(([key, stream]) => {
			const name = stream.name || key;
			const isDefault = stream.default === true;
			return {
				name,
				label: stream.display_name || name,
				format: stream.format ? String(stream.format) : "",
				bitrate: stream.bitrate != null && stream.bitrate !== "" ? String(stream.bitrate) : "",
				sampleRate: stream.sample_rate != null && stream.sample_rate !== "" ? String(stream.sample_rate) : "",
				isDefault,
				listenURL: listenURLFor(id, isDefault ? "" : name),
			} satisfies StreamRow;
		});
		rows.sort((left, right) => {
			if (left.isDefault !== right.isDefault) {
				return left.isDefault ? -1 : 1;
			}
			return left.label.localeCompare(right.label, undefined, { sensitivity: "base" });
		});
		return rows;
	}

	/** Short codec line for one mount. */
	function streamDetail(stream: StreamRow) {
		const parts = [
			stream.format,
			stream.bitrate !== "" ? `${stream.bitrate} kbps` : "",
			stream.sampleRate !== "" ? `${stream.sampleRate} Hz` : "",
		].filter(Boolean);
		return parts.join(" · ");
	}
</script>

<SiteFrame title={`${stationName} | goradio`}>
	{#if loading}
		<p class="status">Loading station…</p>
	{:else if failed || !station}
		<h1>Station unavailable</h1>
		<p class="status">This station could not be loaded.</p>
	{:else}
		<article class="station">
			{#if artworkURL}
				<img class="artwork" src={artworkURL} alt="" />
			{:else}
				<div class="artwork placeholder" aria-hidden="true">{stationName.slice(0, 1)}</div>
			{/if}

			<div class="identity">
				<h1>{stationName}</h1>
				{#if station.genre}
					<p class="genre">{station.genre}</p>
				{/if}
				{#if station.description}
					<p class="description">{station.description}</p>
				{/if}
				<p class="actions">
					<a class="button" href={playerURL}>Listen</a>
				</p>
				<p class="listen">
					<span class="label">Listen link</span>
					<a href={listenURL}>{listenURL}</a>
				</p>
			</div>
		</article>

		<section class="now-playing">
			<h2>Now playing</h2>
			{#if !playingKnown}
				<p class="status">Loading what’s playing…</p>
			{:else if !currentSong}
				<p class="status">Nothing is playing right now.</p>
			{:else}
				<div class="now">
					{#if songArt}
						<img class="song-art" src={songArt} alt="" />
					{:else}
						<div class="song-art placeholder" aria-hidden="true">
							{(songTitle || stationName).slice(0, 1)}
						</div>
					{/if}
					<div class="song">
						{#if songTitle}
							<p class="song-title">{songTitle}</p>
						{/if}
						<p class="song-artist">{songArtist || "Unknown artist"}</p>
						<p class="song-album">{songAlbum || "Unknown album"}</p>
						<p class="song-time">
							<span class="playback">{isPlaying ? "playing" : "paused"}</span>
							<span>
								{elapsedLabel}
								<span aria-hidden="true">/</span>
								{durationLabel || "--:--"}
							</span>
							<span class="listeners">{listenerLabel}</span>
						</p>
					</div>
				</div>
			{/if}
		</section>

		<section>
			<h2>Streams</h2>
			{#if streams.length === 0}
				<p class="status">No streams are published for this station.</p>
			{:else}
				<ul>
					{#each streams as stream (stream.name)}
						<li>
							<div class="stream-title">
								<span>{stream.label}</span>
								{#if stream.isDefault}
									<span class="badge">Default</span>
								{/if}
							</div>
							{#if streamDetail(stream)}
								<p class="detail">{streamDetail(stream)}</p>
							{/if}
							<a class="stream-link" href={stream.listenURL}>{stream.listenURL}</a>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	{/if}
</SiteFrame>

<style>
	h1 {
		margin: 0;
		font-size: 1.85rem;
		font-weight: 700;
		line-height: 1.2;
	}

	h2 {
		margin: 0 0 0.75rem;
		font-size: 1.1rem;
		font-weight: 700;
	}

	.status,
	.description,
	.detail {
		margin: 0;
		color: var(--player-muted);
		line-height: 1.5;
	}

	.station {
		display: grid;
		grid-template-columns: 8.5rem 1fr;
		gap: 1.25rem;
		margin-bottom: 1.75rem;
	}

	.artwork {
		width: 8.5rem;
		height: 8.5rem;
		border-radius: 1.25rem;
		object-fit: cover;
		background: var(--player-panel);
	}

	.placeholder {
		display: grid;
		place-items: center;
		color: var(--player-muted);
		font-size: 2.5rem;
		font-weight: 700;
	}

	.identity {
		display: flex;
		flex-direction: column;
		gap: 0.45rem;
		min-width: 0;
	}

	.genre {
		margin: 0;
		color: var(--player-accent);
		font-size: 0.85rem;
	}

	.actions {
		margin: 0.35rem 0 0;
	}

	.button {
		display: inline-block;
		padding: 0.65rem 1rem;
		border-radius: 999px;
		background: var(--player-accent);
		color: #0b0b0b;
		font-weight: 700;
		text-decoration: none;
	}

	.listen {
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
		min-width: 0;
		margin: 0.35rem 0 0;
	}

	.label {
		color: var(--player-muted);
		font-size: 0.8rem;
	}

	.listen a,
	.stream-link {
		overflow-wrap: anywhere;
		font-size: 0.9rem;
	}

	ul {
		display: grid;
		gap: 0.75rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}

	li {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
		padding: 1rem 1.15rem;
		border-radius: 1.25rem;
		background: var(--player-panel);
	}

	.stream-title {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 700;
	}

	.badge {
		padding: 0.1rem 0.45rem;
		border-radius: 999px;
		background: var(--player-track);
		color: var(--player-muted);
		font-size: 0.75rem;
		font-weight: 700;
	}

	.now-playing {
		margin-bottom: 1.75rem;
	}

	.now {
		display: flex;
		align-items: center;
		gap: 0.85rem;
		padding: 0.85rem 1rem;
		border-radius: 1.25rem;
		background: var(--player-panel);
	}

	.song-art {
		width: 3.5rem;
		height: 3.5rem;
		flex: none;
		border-radius: 0.7rem;
		object-fit: cover;
		background: var(--player-track);
		font-size: 1.25rem;
	}

	.song {
		display: flex;
		flex: 1;
		flex-direction: column;
		gap: 0.1rem;
		min-width: 0;
	}

	.song-title,
	.song-artist,
	.song-album,
	.song-time {
		margin: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.song-title {
		font-weight: 700;
	}

	.song-artist,
	.song-album {
		color: var(--player-muted);
		font-size: 0.9rem;
	}

	.song-time {
		display: flex;
		align-items: baseline;
		gap: 0.65rem;
		margin-top: 0.2rem;
		overflow: visible;
		color: var(--player-text);
		font-size: 0.85rem;
		font-variant-numeric: tabular-nums;
		text-overflow: unset;
	}

	.playback {
		color: var(--player-muted);
	}

	.listeners {
		margin-left: auto;
		color: var(--player-muted);
	}

	@media (max-width: 36rem) {
		.station {
			grid-template-columns: 1fr;
		}
	}
</style>
