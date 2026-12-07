<script lang="ts">
	import Navbar from "@/components/site/Navbar.svelte";
	import { showPlayNav } from "@/components/site/showNav";

	/**
	 * The site shell already shows the bar when this document is framed.
	 * A top-level visit keeps its own bar.
	 */
	const embedded = window.parent !== window;

	/** Station whose stylesheet should follow this dev player page. */
	const themeStationID =
		new URLSearchParams(window.location.search).get("station") ??
		window.location.pathname.match(/^\/stations\/([^/]+)\/player\/?$/)?.[1] ??
		"";

	/** Station info fields that point at a theme file and the play page bar. */
	type StationInfo = {
		player_ui?: {
			stylesheet?: string;
			show_nav?: boolean;
		};
	};

	/** True when the station manifest shows the bar on the play page. */
	let manifestShowNav = $state(true);

	/** True after /info has answered, so the bar does not flash on and off. */
	let navReady = $state(false);

	/**
	 * Standalone play page bar.
	 * A framed document leaves the bar to the shell.
	 */
	const showNav = $derived(navReady && !embedded && showPlayNav(manifestShowNav));

	/** Attach a station theme when this page was not served with one already. */
	$effect(() => {
		const stationID = themeStationID;
		if (!stationID) {
			navReady = true;
			return;
		}
		navReady = false;
		let cancelled = false;
		let link: HTMLLinkElement | null = null;
		const onDevPlayerPage = window.location.pathname.includes("/pages/station/player/");

		void fetch(`/stations/${encodeURIComponent(stationID)}/info`, {
			headers: { Accept: "application/json" },
			cache: "no-store",
		})
			.then((response) => (response.ok ? (response.json() as Promise<StationInfo>) : null))
			.then((body) => {
				if (cancelled) {
					return;
				}
				manifestShowNav = body?.player_ui?.show_nav !== false;
				navReady = true;
				const sheet = body?.player_ui?.stylesheet;
				if (!onDevPlayerPage || !sheet) {
					return;
				}
				link = document.createElement("link");
				link.rel = "stylesheet";
				link.href = `/stations/${encodeURIComponent(stationID)}/player/${sheet}`;
				document.head.appendChild(link);
			})
			.catch(() => {
				if (!cancelled) {
					navReady = true;
				}
			});

		return () => {
			cancelled = true;
			link?.remove();
		};
	});
</script>

<!-- Default player document. The bar links back into the installable site. -->
<div class="player-page">
	{#if showNav}
		<Navbar />
	{/if}
	<div class="stage">
		<goradio-player></goradio-player>
	</div>
</div>

<style>
	.player-page {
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
</style>
