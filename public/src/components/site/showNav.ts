/**
 * Reports whether the play page should show the site bar.
 * The bar shows unless the manifest sets show_nav false or ?show_nav=false.
 */
export function showPlayNav(manifestShowNav: boolean, search = window.location.search) {
	const requested = new URLSearchParams(search).get("show_nav");
	if (requested === "false") {
		return false;
	}
	return manifestShowNav;
}
