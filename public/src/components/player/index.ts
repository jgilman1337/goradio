import { type Component, mount, unmount } from "svelte";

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
		this.remount();
	}

	/**
	 * Unmounts the Svelte player when the element leaves the document.
	 */
	disconnectedCallback(): void {
		this.unmount();
	}

	/** Replaces the mounted Svelte player, used by HMR updates. */
	remount(): void {
		this.unmount();

		const stationID =
			this.getAttribute("station-id") ??
			window.location.pathname.match(/^\/stations\/([^/]+)\/player\/?$/)?.[1] ??
			new URLSearchParams(window.location.search).get("station");
		const endpoint =
			this.getAttribute("stream") ??
			this.getAttribute("endpoint") ??
			(stationID ? `${window.location.origin}/stations/${stationID}/listen` : "");

		this.component = mount(Player as Component, {
			target: this,
			props: {
				endpoint,
				stationId: stationID ?? "",
				stationName: this.getAttribute("station-name") ?? "",
			},
		});
	}

	/** Unmounts the current Svelte player instance. */
	unmount(): void {
		if (this.component) {
			unmount(this.component);
			this.component = null;
		}
	}
}

const ELEMENT_NAME = "goradio-player";

if (!customElements.get(ELEMENT_NAME)) {
	customElements.define(ELEMENT_NAME, GoradioPlayerElement);
}

if (import.meta.hot) {
	import.meta.hot.accept(() => {
		document.querySelectorAll(ELEMENT_NAME).forEach((element) => {
			if (element instanceof GoradioPlayerElement) {
				element.remount();
			}
		});
	});
}
