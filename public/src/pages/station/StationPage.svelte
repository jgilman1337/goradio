<script lang="ts">
	import { onMount } from "svelte";

	import SiteFrame from "@/components/site/SiteFrame.svelte";
	import { artworkSource } from "@/core/player/utils";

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

	/** Load the station manifest that backs this page. */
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

		void fetch(`/stations/${encodeURIComponent(stationID)}/info`, {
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

	@media (max-width: 36rem) {
		.station {
			grid-template-columns: 1fr;
		}
	}
</style>
