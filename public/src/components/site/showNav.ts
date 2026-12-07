/**
 * Reports whether the play page should show the site bar.
 * The station player_ui opts in. ?show_nav=false hides the bar for that visit.
 */
export function showPlayNav(manifestShowNav: boolean, search = window.location.search) {
	const requested = new URLSearchParams(search).get("show_nav");
	if (requested === "false") {
		return false;
	}
	return manifestShowNav;
}
