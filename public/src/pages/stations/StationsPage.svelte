<script lang="ts">
	import { onMount } from "svelte";

	import SiteFrame from "@/components/site/SiteFrame.svelte";
	import { artworkSource } from "@/core/player/utils";

	/** Public fields used to render one station card. */
	type StationSummary = {
		id: string;
		display_name?: string;
		description?: string;
		genre?: string;
		unlisted?: boolean;
		artwork?: unknown;
	};

	/** Listener-facing label for one station row. */
	function stationLabel(station: StationSummary) {
		return station.display_name || station.id;
	}

	/** JSON body for GET /stations. */
	type StationListResponse = {
		stations?: Record<string, StationSummary>;
	};

	/** Listed stations, sorted for display. */
	let stations = $state<StationSummary[]>([]);

	/** True until the first list request settles. */
	let loading = $state(true);

	/** Set when the list request fails. */
	let failed = $state(false);

	/** Load public stations and drop any unlisted entries the payload still contains. */
	onMount(() => {
		let cancelled = false;

		const finish = () => {
			if (!cancelled) {
				loading = false;
			}
		};

		void fetch("/stations", {
			headers: { Accept: "application/json" },
			cache: "no-store",
		})
			.then((response) => {
				if (!response.ok) {
					throw new Error(`station list returned ${response.status}`);
				}
				return response.json() as Promise<StationListResponse>;
			})
			.then((body) => {
				if (cancelled) {
					return;
				}
				const listed = Object.values(body.stations ?? {}).filter(
					(station) => station.id !== "" && station.unlisted !== true,
				);
				listed.sort((left, right) =>
					(left.display_name || left.id).localeCompare(right.display_name || right.id, undefined, {
						sensitivity: "base",
					}),
				);
				stations = listed;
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
</script>

<SiteFrame title="Stations | goradio">
	<h1>Stations</h1>
	<p class="lede">Public stations on this server. Unlisted stations are omitted.</p>

	{#if loading}
		<p class="status">Loading stations…</p>
	{:else if failed}
		<p class="status">The station list could not be loaded.</p>
	{:else if stations.length === 0}
		<p class="status">No public stations are available.</p>
	{:else}
		<ul>
			{#each stations as station (station.id)}
				{@const artworkURL = artworkSource(station.artwork)}
				{@const label = stationLabel(station)}
				<li>
					<a class="card" href={`/stations/${encodeURIComponent(station.id)}`}>
						{#if artworkURL}
							<img class="artwork" src={artworkURL} alt="" />
						{:else}
							<div class="artwork placeholder" aria-hidden="true">{label.slice(0, 1)}</div>
						{/if}
						<span class="details">
							<span class="name">{label}</span>
							{#if station.genre}
								<span class="genre">{station.genre}</span>
							{/if}
							{#if station.description}
								<span class="description">{station.description}</span>
							{/if}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</SiteFrame>

<style>
	h1 {
		margin: 0 0 0.5rem;
		font-size: 1.85rem;
		font-weight: 700;
		line-height: 1.2;
	}

	.lede,
	.status {
		margin: 0 0 1.25rem;
		color: var(--player-muted);
		line-height: 1.5;
	}

	ul {
		display: grid;
		gap: 0.75rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.card {
		display: flex;
		flex-direction: row;
		align-items: center;
		gap: 1rem;
		padding: 1rem 1.15rem;
		border-radius: 1.5rem;
		background: var(--player-panel);
		color: inherit;
		text-decoration: none;
	}

	.artwork {
		flex-shrink: 0;
		width: 4rem;
		height: 4rem;
		border-radius: 0.85rem;
		object-fit: cover;
		background: color-mix(in srgb, var(--player-panel) 70%, var(--player-muted));
	}

	.placeholder {
		display: grid;
		place-items: center;
		color: var(--player-muted);
		font-size: 1.35rem;
		font-weight: 700;
		text-transform: uppercase;
	}

	.details {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
		min-width: 0;
	}

	.card:hover,
	.card:focus-visible {
		outline: 2px solid var(--player-accent);
		outline-offset: 2px;
	}

	.name {
		font-size: 1.15rem;
		font-weight: 700;
	}

	.genre {
		color: var(--player-accent);
		font-size: 0.85rem;
	}

	.description {
		color: var(--player-muted);
		line-height: 1.45;
	}
</style>
