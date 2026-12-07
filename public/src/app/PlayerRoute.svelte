<script lang="ts">
	import { appRoute } from "@/app/router.svelte";
	import Player from "@/components/player/Player.svelte";

	/** Station info fields that choose the player document. */
	type StationInfo = {
		player_ui?: {
			index_name?: string;
			stylesheet?: string;
		};
	};

	/** True until /info says whether this station ships its own player. */
	let loading = $state(true);

	/** True when the station player is a separate document framed by the shell. */
	let framed = $state(false);

	/** Absolute listen URL for the built-in player. */
	const listenURL = $derived(`${window.location.origin}/stations/${encodeURIComponent(appRoute.id)}/listen`);

	/** Frame address for a station that ships its own player page. */
	const frameURL = $derived(`/stations/${encodeURIComponent(appRoute.id)}/player/`);

	/** Choose the built-in player or the station's own page. */
	$effect(() => {
		const stationID = appRoute.id;
		let cancelled = false;
		loading = true;
		framed = false;

		void fetch(`/stations/${encodeURIComponent(stationID)}/info`, {
			headers: { Accept: "application/json" },
			cache: "no-store",
		})
			.then((response) => (response.ok ? (response.json() as Promise<StationInfo>) : null))
			.then((body) => {
				if (cancelled) {
					return;
				}
				const playerUI = body?.player_ui;
				framed = Boolean(playerUI?.index_name || playerUI?.stylesheet);
				loading = false;
			})
			.catch(() => {
				if (!cancelled) {
					framed = false;
					loading = false;
				}
			});

		return () => {
			cancelled = true;
		};
	});
</script>

<div class="player-route" class:framed>
	{#if loading}
		<p>Loading player…</p>
	{:else if framed}
		<iframe title="Station player" src={frameURL}></iframe>
	{:else}
		<Player stationId={appRoute.id} endpoint={listenURL} />
	{/if}
</div>

<style>
	.player-route {
		min-height: 100vh;
	}

	.player-route.framed {
		min-height: 100vh;
	}

	p {
		margin: 0;
		padding: 2rem 1.25rem;
		color: var(--player-muted);
		text-align: center;
	}

	iframe {
		display: block;
		width: 100%;
		height: 100vh;
		border: 0;
	}
</style>
