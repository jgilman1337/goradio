<script lang="ts">
	import { appRoute, parseRoute } from "@/app/router.svelte";

	/**
	 * Route shown in the bar.
	 * The shell updates appRoute on client navigation. The standalone player
	 * document never installs that router, so its address comes from the URL.
	 */
	const route = $derived.by(() => {
		const locationRoute = parseRoute(window.location.pathname);
		const routerMatchesLocation = appRoute.path === locationRoute.path;
		const routerIsUntouchedHome = appRoute.name === "home" && appRoute.path === "/" && locationRoute.path !== "/";
		if (routerMatchesLocation || !routerIsUntouchedHome) {
			return { name: appRoute.name, path: appRoute.path, id: appRoute.id };
		}
		return { name: locationRoute.name, path: locationRoute.path, id: locationRoute.id };
	});

	/** Station id when the address is a station page or its player. */
	const stationId = $derived(route.id);

	/** Station page address for the current station. */
	const stationPath = $derived(stationId ? `/stations/${encodeURIComponent(stationId)}` : "");

	/** Default player address for the current station. */
	const playerPath = $derived(stationId ? `${stationPath}/player/` : "");

	/** Station and Listen apply only on a station about or listen page. */
	const stationNavEnabled = $derived(route.name === "station" || route.name === "player");

	/**
	 * Navbar logo from the PWA public folder.
	 * Dev serves publicDir at `/`; production serves the same files under `/static/`.
	 */
	const logoSrc = `${import.meta.env.BASE_URL}icons/logo-128.png`;
</script>

<header class="bar">
	<a class="brand" href="/">
		<img class="brand-logo" src={logoSrc} width="128" height="128" alt="" />
		<span class="brand-text">goradio</span>
	</a>
	<nav aria-label="Site">
		<a href="/" aria-current={route.path === "/" ? "page" : undefined}>About</a>
		<a href="/stations" aria-current={route.path === "/stations" ? "page" : undefined}>Stations</a>
		{#if stationNavEnabled}
			<a href={stationPath} aria-current={route.name === "station" ? "page" : undefined}>Station</a>
			<a href={playerPath} aria-current={route.name === "player" ? "page" : undefined}>Listen</a>
		{:else}
			<span class="disabled" aria-disabled="true">Station</span>
			<span class="disabled" aria-disabled="true">Listen</span>
		{/if}
	</nav>
</header>

<style>
	.bar {
		--player-accent: #3d9cfd;
		position: sticky;
		top: 0;
		z-index: 20;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		width: 100%;
		min-height: 3.25rem;
		padding: calc(0.75rem + env(safe-area-inset-top)) 1.25rem 0.75rem;
		border-bottom: 1px solid color-mix(in srgb, var(--player-text) 12%, transparent);
		background: color-mix(in srgb, var(--player-bg) 92%, transparent);
		backdrop-filter: blur(12px);
	}

	.brand {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		color: var(--player-text);
		font-size: 1.15rem;
		font-weight: 700;
		text-decoration: none;
	}

	.brand-logo {
		width: 2rem;
		height: 2rem;
		flex-shrink: 0;
		object-fit: contain;
	}

	.brand-text {
		line-height: 1;
	}

	nav {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.75rem 1rem;
	}

	nav a {
		color: var(--player-muted);
		font-size: 0.95rem;
		text-decoration: none;
	}

	nav a[aria-current="page"] {
		color: var(--player-text);
		text-decoration: underline;
		text-decoration-color: var(--player-accent);
		text-underline-offset: 0.3rem;
	}

	nav .disabled {
		color: color-mix(in srgb, var(--player-muted) 50%, transparent);
		font-size: 0.95rem;
		cursor: not-allowed;
		user-select: none;
	}
</style>
