import { mount } from "svelte";

import "@/styles/base";

import HomePage from "./HomePage.svelte";

/** Find the page mount point declared by the about HTML shell. */
const target = document.getElementById("app");
if (!target) {
	throw new Error("Missing #app mount target");
}

/** Mount the about page. */
mount(HomePage, { target });
