/**
 * Client routes for the installable site shell.
 * Listen and API URLs stay full page loads.
 */

/** Pages the shell can render without asking the server for a new document. */
export type ShellPage = "home" | "stations" | "station" | "player" | "unknown";

/**
 * Current shell location.
 */
export const appRoute = $state({
	/** Which shell page is visible. */
	name: "home" as ShellPage,
	/** Pathname with no trailing slash. */
	path: "/",
	/** Station id when name is station. */
	id: "",
});

/**
 * Reads a pathname into the shell route.
 */
export function parseRoute(pathname: string) {
	const path = pathname.replace(/\/+$/, "") || "/";
	if (path === "/" || path === "/index.html" || path === "/src/index.html") {
		return { name: "home" as const, path: "/", id: "" };
	}
	if (path === "/stations") {
		return { name: "stations" as const, path, id: "" };
	}
	const player = path.match(/^\/stations\/([^/]+)\/player$/);
	if (player) {
		return { name: "player" as const, path, id: decodeURIComponent(player[1]) };
	}
	const station = path.match(/^\/stations\/([^/]+)$/);
	if (station) {
		return { name: "station" as const, path, id: decodeURIComponent(station[1]) };
	}
	return { name: "unknown" as const, path, id: "" };
}

/**
 * Reports whether a pathname is part of the installable shell.
 */
export function isShellPath(pathname: string) {
	const route = parseRoute(pathname);
	if (pathname === "/index.html" || pathname === "/src/index.html") {
		return true;
	}
	return route.name !== "unknown" && route.path === (pathname.replace(/\/+$/, "") || "/");
}

/**
 * Copies a parsed route into the reactive shell state.
 */
function applyRoute(pathname: string) {
	const next = parseRoute(pathname);
	appRoute.name = next.name;
	appRoute.path = next.path;
	appRoute.id = next.id;
}

/**
 * Opens a shell URL without reloading the document.
 */
export function navigate(url: URL) {
	const next = `${url.pathname}${url.search}${url.hash}`;
	const current = `${window.location.pathname}${window.location.search}${window.location.hash}`;
	if (next === current) {
		return;
	}
	history.pushState({}, "", next);
	applyRoute(url.pathname);
}

/**
 * Follows in-shell links and leaves stream links to the browser.
 */
function onClick(event: MouseEvent) {
	if (event.defaultPrevented || event.button !== 0) {
		return;
	}
	if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
		return;
	}
	const target = event.target;
	if (!(target instanceof Element)) {
		return;
	}
	const anchor = target.closest("a");
	if (!(anchor instanceof HTMLAnchorElement) || anchor.hasAttribute("download")) {
		return;
	}
	if (anchor.target && anchor.target !== "_self") {
		return;
	}
	const url = new URL(anchor.href, window.location.href);
	if (url.origin !== window.location.origin || !isShellPath(url.pathname)) {
		return;
	}
	event.preventDefault();
	navigate(url);
}

/**
 * Tracks back and forward navigation and in-shell link clicks.
 */
export function installRouter() {
	applyRoute(window.location.pathname);
	window.addEventListener("popstate", () => {
		applyRoute(window.location.pathname);
	});
	document.addEventListener("click", onClick);
}
