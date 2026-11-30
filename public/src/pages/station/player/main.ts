import { mount } from "svelte";

import "@/components/player";
import "@/styles/base";

import PlayerPage from "./PlayerPage.svelte";

/** Find the page mount point declared by the player HTML shell. */
const target = document.getElementById("app");
if (!target) {
	throw new Error("Missing #app mount target");
}

/** Mount the default player page component. */
mount(PlayerPage, { target });
