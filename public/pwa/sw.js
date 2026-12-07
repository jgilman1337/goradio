/**
 * Caches the site shell and static assets.
 * Stream, player, and API requests are left to the browser.
 */

const CACHE = "goradio-shell-v4";

/**
 * Reports whether the URL is the station player entry, not a file beneath it.
 * @param {URL} url
 */
function isPlayerEntry(url) {
	return /^\/stations\/[^/]+\/player\/?$/.test(url.pathname);
}

/**
 * Reports whether the URL asks for the raw station player document.
 * @param {URL} url
 */
function isPlayerDocument(url) {
	return isPlayerEntry(url) && url.searchParams.get("player") === "document";
}

/**
 * Reports whether the worker must not handle this URL.
 * @param {Request} request
 * @param {URL} url
 */
function leaveToBrowser(request, url) {
	if (url.origin !== self.location.origin || isPlayerDocument(url)) {
		return true;
	}
	// A top-level player visit is the site shell. A frame load is the player document.
	if (isPlayerEntry(url) && request.destination === "document") {
		return false;
	}
	if (url.pathname.startsWith("/stations/") && url.pathname !== "/stations") {
		const rest = url.pathname.slice("/stations/".length);
		const slash = rest.indexOf("/");
		if (slash !== -1) {
			return true;
		}
	}
	return false;
}

/**
 * Reports whether a navigation is one of the shell documents.
 * @param {URL} url
 */
function isShellNavigation(url) {
	if (url.pathname === "/") {
		return true;
	}
	if (url.pathname === "/stations" || url.pathname === "/stations/") {
		return true;
	}
	if (isPlayerDocument(url)) {
		return false;
	}
	if (isPlayerEntry(url)) {
		return true;
	}
	return /^\/stations\/[^/]+\/?$/.test(url.pathname);
}

/**
 * Returns a cached static file, then stores a fresh copy.
 * @param {Request} request
 */
async function cacheFirst(request) {
	const cache = await caches.open(CACHE);
	const cached = await cache.match(request);
	if (cached) {
		return cached;
	}
	const response = await fetch(request);
	if (response.ok) {
		await cache.put(request, response.clone());
	}
	return response;
}

/**
 * Prefers the network for a shell document and falls back to the cached copy.
 * @param {Request} request
 */
async function networkFirst(request) {
	const cache = await caches.open(CACHE);
	try {
		const response = await fetch(request);
		if (response.ok && !response.redirected) {
			try {
				await cache.put(request, response.clone());
			} catch {
				// Redirected responses cannot be stored. The page still loads.
			}
		}
		return response;
	} catch {
		const cached = (await cache.match(request)) || (await cache.match("/"));
		if (cached) {
			return cached;
		}
		return Response.error();
	}
}

self.addEventListener("install", (event) => {
	event.waitUntil(
		caches
			.open(CACHE)
			.then((cache) => cache.add("/"))
			.then(() => self.skipWaiting()),
	);
});

self.addEventListener("activate", (event) => {
	event.waitUntil(
		caches
			.keys()
			.then((keys) => Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key))))
			.then(() => self.clients.claim()),
	);
});

self.addEventListener("fetch", (event) => {
	const request = event.request;
	if (request.method !== "GET") {
		return;
	}
	const url = new URL(request.url);
	if (leaveToBrowser(request, url)) {
		return;
	}
	if (url.pathname.startsWith("/static/")) {
		event.respondWith(cacheFirst(request));
		return;
	}
	if (request.mode === "navigate" && request.destination === "document" && isShellNavigation(url)) {
		event.respondWith(networkFirst(request));
	}
});
