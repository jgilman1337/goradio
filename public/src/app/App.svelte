<script lang="ts">
	import SiteFrame from "@/components/site/SiteFrame.svelte";
	import HomePage from "@/pages/home/HomePage.svelte";
	import StationPage from "@/pages/station/StationPage.svelte";
	import StationsPage from "@/pages/stations/StationsPage.svelte";

	import PlayerRoute from "./PlayerRoute.svelte";
	import { appRoute } from "./router.svelte";
</script>

{#if appRoute.name === "home"}
	<HomePage />
{:else if appRoute.name === "stations"}
	<StationsPage />
{:else if appRoute.name === "station"}
	{#key appRoute.id}
		<StationPage />
	{/key}
{:else if appRoute.name === "player"}
	{#key appRoute.id}
		<PlayerRoute />
	{/key}
{:else}
	<SiteFrame title="Not found | goradio">
		<h1>Page not found</h1>
		<p>This address is not part of the site.</p>
	</SiteFrame>
{/if}

<style>
	h1 {
		margin: 0 0 0.75rem;
		font-size: 1.85rem;
		font-weight: 700;
		line-height: 1.2;
	}

	p {
		margin: 0;
		color: var(--player-muted);
		line-height: 1.5;
	}
</style>
