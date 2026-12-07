<script lang="ts">
	import Navbar from "@/components/site/Navbar.svelte";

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

	/** Station info fields that point at a theme file. */
	type StationInfo = {
		player_ui?: {
			stylesheet?: string;
		};
	};

	/** Attach a station theme when this page was not served with one already. */
	$effect(() => {
		const stationID = themeStationID;
		const onDevPlayerPage = window.location.pathname.includes("/pages/station/player/");
		if (!stationID || !onDevPlayerPage) {
			return;
		}
		let cancelled = false;
		let link: HTMLLinkElement | null = null;

		void fetch(`/stations/${encodeURIComponent(stationID)}/info`, {
			headers: { Accept: "application/json" },
			cache: "no-store",
		})
			.then((response) => (response.ok ? (response.json() as Promise<StationInfo>) : null))
			.then((body) => {
				if (cancelled) {
					return;
				}
				const sheet = body?.player_ui?.stylesheet;
				if (!sheet) {
					return;
				}
				link = document.createElement("link");
				link.rel = "stylesheet";
				link.href = `/stations/${encodeURIComponent(stationID)}/player/${sheet}`;
				document.head.appendChild(link);
			})
			.catch(() => {});

		return () => {
			cancelled = true;
			link?.remove();
		};
	});
</script>

<!-- Default player document. The bar links back into the installable site. -->
<div class="player-page">
	{#if !embedded}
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
