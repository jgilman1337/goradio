import { mount } from "svelte";

import "@/styles/base";

import StationsPage from "./StationsPage.svelte";

/** Find the page mount point declared by the stations HTML shell. */
const target = document.getElementById("app");
if (!target) {
	throw new Error("Missing #app mount target");
}

/** Mount the public station list. */
mount(StationsPage, { target });
