import { mount } from "svelte";

import "@fontsource/noto-sans/400.css";
import "@fontsource/noto-sans/700.css";
import "@fontsource/noto-sans-arabic/400.css";
import "@fontsource/noto-sans-arabic/700.css";
import "@fontsource/noto-sans-jp/400.css";
import "@fontsource/noto-sans-jp/700.css";

import "@/components/player";

import PlayerPage from "./PlayerPage.svelte";

/** Find the page mount point declared by the player HTML shell. */
const target = document.getElementById("app");
if (!target) {
	throw new Error("Missing #app mount target");
}

/** Mount the default player page component. */
mount(PlayerPage, { target });
