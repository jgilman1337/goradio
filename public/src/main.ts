import { mount } from "svelte";

import "@/styles/base";

import App from "./app/App.svelte";
import { installRouter } from "./app/router.svelte";

/** Find the shell mount point. */
const target = document.getElementById("app");
if (!target) {
	throw new Error("Missing #app mount target");
}

/** Keep About, Stations, and station pages in one document. */
installRouter();

/** Mount the site shell. */
mount(App, { target });

/** Point the manifest at the site root. The production build rewrites root URLs in HTML under /static/. */
const manifest = document.createElement("link");
manifest.rel = "manifest";
manifest.href = "/manifest.webmanifest";
document.head.appendChild(manifest);

/** Register the installable app. Player documents do not do this. */
if (import.meta.env.PROD && "serviceWorker" in navigator) {
	void navigator.serviceWorker.register("/sw.js", { scope: "/" });
}
