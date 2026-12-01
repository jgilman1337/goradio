import { mount } from "svelte";

import "@/styles/base";

import StationPage from "./StationPage.svelte";

/** Find the page mount point declared by the station HTML shell. */
const target = document.getElementById("app");
if (!target) {
	throw new Error("Missing #app mount target");
}

/** Mount the public station page. */
mount(StationPage, { target });
