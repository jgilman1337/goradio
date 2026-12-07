<script lang="ts">
	import { onMount } from "svelte";

	import SiteFrame from "@/components/site/SiteFrame.svelte";

	/** Server version from GET /version, when the request succeeds. */
	let version = $state("");

	/** Site logo from the PWA public folder (dev: `/icons/…`, production: `/static/icons/…`). */
	const logoSrc = `${import.meta.env.BASE_URL}icons/logo-128.png`;

	/** Load the running server version for the page footer. */
	onMount(() => {
		let cancelled = false;

		void fetch("/version", { cache: "no-store" })
			.then((response) => (response.ok ? response.json() : null))
			.then((body: { version?: string } | null) => {
				if (!cancelled && body?.version) {
					version = body.version;
				}
			})
			.catch(() => {});

		return () => {
			cancelled = true;
		};
	});
</script>

<SiteFrame title="goradio">
	<header class="hero">
		<div class="hero-brand">
			<img class="hero-logo" src={logoSrc} width="128" height="128" alt="" />
			<h1>goradio</h1>
		</div>
		<h3 class="tagline">A radio server you run yourself</h3>
	</header>
	<p class="lede">
		goradio plays each station as one continuous stream. Listeners use the web player in a browser, or any client
		that can open an Icecast-style stream.
	</p>
	<p class="actions">
		<a class="button" href="/stations">Browse stations</a>
	</p>

	<section class="panel">
		<h2>Stations</h2>
		<p>
			A station is a <code>*.goradio.yml</code> manifest in the configured stations directory. The manifest names the
			station, points at its audio library, and sets how the stream is encoded. Artwork and an optional player theme
			live beside that file.
		</p>
		<p>
			A station marked unlisted is left off the public list. It still plays for anyone who has its direct address.
		</p>
	</section>

	<section class="panel">
		<h2>Listening</h2>
		<p>
			The station list links to each public station. That page shows the station artwork, its streams, and the
			listen link at
			<code>/stations/&#123;id&#125;/listen</code>. The browser player is at
			<code>/stations/&#123;id&#125;/player/</code>.
		</p>
	</section>

	<section class="panel">
		<h2>Plugins</h2>
		<p>
			Optional Lua plugins can line up tracks ahead of the library. The library keeps the stream going until a
			plugin item is ready to play.
		</p>
	</section>

	{#if version}
		<p class="version">goradio {version}</p>
	{/if}
</SiteFrame>

<style>
	.hero {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.75rem;
		margin-bottom: 0.75rem;
	}

	.hero-brand {
		display: flex;
		align-items: center;
		gap: 1rem;
	}

	.hero-logo {
		width: clamp(7rem, 20vw, 9rem);
		height: clamp(7rem, 20vw, 9rem);
		flex-shrink: 0;
		object-fit: contain;
	}

	.hero-brand h1 {
		margin: 0;
		font-size: clamp(1.85rem, 6vw, 2.35rem);
		font-weight: 700;
		line-height: 1;
	}

	h3.tagline {
		margin: 0;
		color: var(--player-muted);
		font-size: 1.2rem;
		font-weight: 600;
		line-height: 1.3;
	}

	h2 {
		margin: 0 0 0.5rem;
		font-size: 1.1rem;
		font-weight: 700;
	}

	p {
		margin: 0;
		line-height: 1.5;
	}

	.lede {
		color: var(--player-muted);
		font-size: 1.05rem;
	}

	.actions {
		margin: 1.25rem 0 1.75rem;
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

	.panel {
		margin-bottom: 1rem;
		padding: 1.25rem 1.25rem 1.35rem;
		border-radius: 1.5rem;
		background: var(--player-panel);
	}

	.panel p + p {
		margin-top: 0.75rem;
	}

	code {
		font-size: 0.9em;
	}

	.version {
		margin-top: 1.25rem;
		color: var(--player-muted);
		font-size: 0.85rem;
	}
</style>
