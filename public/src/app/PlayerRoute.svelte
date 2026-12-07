<script lang="ts">
	import { appRoute } from "@/app/router.svelte";
	import Player from "@/components/player/Player.svelte";
	import Navbar from "@/components/site/Navbar.svelte";
	import { showPlayNav } from "@/components/site/showNav";

	/** Station info fields that choose the player document and its bar. */
	type StationInfo = {
		show_nav?: boolean;
		player_ui?: {
			index_name?: string;
			stylesheet?: string;
			show_nav?: boolean;
		};
	};

	/** True until /info says whether this station ships its own player. */
	let loading = $state(true);

	/** True when the station player is a separate document framed by the shell. */
	let framed = $state(false);

	/** True when the station ships its own player HTML, not only a stylesheet. */
	let usesCustomIndex = $state(false);

	/** True when the station manifest shows the bar on the play page. */
	let manifestShowNav = $state(true);

	/**
	 * Play page bar. The manifest opts in, and ?show_nav=false hides it.
	 * Reading the route keeps the query in step with client navigation.
	 */
	const showNav = $derived.by(() => {
		void appRoute.path;
		return !loading && showPlayNav(manifestShowNav);
	});

	/** Absolute listen URL for the built-in player. */
	const listenURL = $derived(`${window.location.origin}/stations/${encodeURIComponent(appRoute.id)}/listen`);

	/**
	 * Frame address for a station player document.
	 * Dev frames the live player page. A custom index, and production, use the server document.
	 */
	const frameURL = $derived(
		import.meta.env.DEV && !usesCustomIndex
			? `/pages/station/player/index.html?station=${encodeURIComponent(appRoute.id)}`
			: `/stations/${encodeURIComponent(appRoute.id)}/player/?player=document`,
	);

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
				usesCustomIndex = Boolean(playerUI?.index_name);
				framed = Boolean(playerUI?.index_name || playerUI?.stylesheet);
				manifestShowNav = body?.player_ui?.show_nav !== false;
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
	{#if showNav}
		<Navbar />
	{/if}
	<div class="stage" class:framed>
		{#if loading}
			<p>Loading player…</p>
		{:else if framed}
			<iframe title="Station player" src={frameURL}></iframe>
		{:else}
			<Player stationId={appRoute.id} endpoint={listenURL} />
		{/if}
	</div>
</div>

<style>
	.player-route {
		display: flex;
		flex-direction: column;
		width: 100%;
		min-height: 100vh;
	}

	.stage {
		display: grid;
		flex: 1;
		place-items: center;
		width: 100%;
		padding: 1.25rem 0 2rem;
	}

	.player-route.framed {
		height: 100vh;
		overflow: hidden;
	}

	.stage.framed {
		display: flex;
		min-height: 0;
		padding: 0;
	}

	p {
		margin: 0;
		padding: 2rem 1.25rem;
		color: var(--player-muted);
		text-align: center;
	}

	iframe {
		display: block;
		flex: 1;
		width: 100%;
		height: 100%;
		min-height: 0;
		border: 0;
	}
</style>
