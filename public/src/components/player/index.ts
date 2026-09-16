import { mount, unmount, type Component } from "svelte";
import Player from "@/components/player/Player.svelte";

/**
 * Custom element exposing the reusable Goradio Svelte player component.
 *
 * Station pages can use this element without importing Svelte or knowing the
 * internal component tree.
 */
export class GoradioPlayerElement extends HTMLElement {
	/** Svelte component instance mounted into this custom element. */
	private component: ReturnType<typeof mount> | null = null;

	/**
	 * Mounts the Svelte player when the element enters the document.
	 */
	connectedCallback(): void {
		// Allow station pages and the Vite development page to provide the
		// station through an attribute, route, or query parameter.
		const stationID =
			this.getAttribute("station-id") ??
			window.location.pathname.match(/^\/stations\/([^/]+)\/player\/?$/)?.[1] ??
			new URLSearchParams(window.location.search).get("station");
		const endpoint =
			this.getAttribute("stream") ??
			this.getAttribute("endpoint") ??
			(stationID ? `${window.location.origin}/stations/${stationID}/listen` : "");

		// Mount the reusable Svelte player into the custom-element host.
		this.component = mount(Player as Component, {
			target: this,
			props: {
				endpoint,
				stationName: this.getAttribute("station-name") ?? "Goradio",
			},
		});
	}

	/**
	 * Unmounts the Svelte player when the element leaves the document.
	 */
	disconnectedCallback(): void {
		if (this.component) {
			unmount(this.component);
			this.component = null;
		}
	}
}

customElements.define("goradio-player", GoradioPlayerElement);
