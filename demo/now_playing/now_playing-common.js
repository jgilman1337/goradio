export function formatMS(ms) {
	if (!Number.isFinite(ms) || ms < 0) {
		ms = 0;
	}
	const total = Math.floor(ms / 1000);
	const m = Math.floor(total / 60);
	const s = total % 60;
	return m + ":" + String(s).padStart(2, "0");
}

export function artSrc(track) {
	const art = track && track.artwork;
	if (!art || !art.data) {
		return "";
	}
	const mime = art.mime_type || "application/octet-stream";
	return "data:" + mime + ";base64," + art.data;
}

export function artKey(track) {
	const art = track && track.artwork;
	if (!art || !art.data) {
		return "";
	}
	const data = String(art.data);
	return "ws:" + (art.mime_type || "") + ":" + data.length + ":" + data.slice(0, 24) + data.slice(-24);
}

export function bytesKey(data) {
	if (!data) {
		return "";
	}
	const len = data.length;
	let h = len >>> 0;
	const step = Math.max(1, Math.floor(len / 48));
	for (let i = 0; i < len; i += step) {
		h = Math.imul(h, 33) + (data[i] || 0) >>> 0;
	}
	return len + ":" + h;
}

export function setCover(el, src, alt, key, playButton) {
	const nextKey = key || src || "";
	if (el.dataset.coverKey === nextKey && (!src || el.querySelector("img"))) {
		return;
	}
	el.dataset.coverKey = nextKey;
	const btn = playButton || null;
	if (!src) {
		el.querySelectorAll("img").forEach((img) => img.remove());
		return;
	}
	const existing = el.querySelector("img");
	if (existing) {
		if (existing.getAttribute("src") !== src) {
			existing.src = src;
		}
		existing.alt = alt || "";
		return;
	}
	const img = document.createElement("img");
	img.alt = alt || "";
	img.src = src;
	if (btn) {
		el.insertBefore(img, btn);
		return;
	}
	el.replaceChildren(img);
}

export function trackKey(track) {
	return (track && (track.path || track.title)) || "";
}

export function fillTileTitle(label, text) {
	const inner = document.createElement("span");
	inner.className = "tile-title-inner";
	const copy = document.createElement("span");
	copy.className = "tile-title-copy";
	copy.textContent = text || "";
	inner.append(copy);
	label.replaceChildren(inner);
	label.title = text || "";
}

export function startOverflowMarquees(root) {
	requestAnimationFrame(() => {
		for (const label of root.querySelectorAll(".tile-title")) {
			const inner = label.querySelector(".tile-title-inner");
			const copy = label.querySelector(".tile-title-copy");
			if (!inner || !copy) {
				continue;
			}
			label.classList.remove("is-marquee");
			inner.replaceChildren(copy);
			if (copy.scrollWidth - label.clientWidth <= 1) {
				continue;
			}
			inner.append(copy.cloneNode(true));
			label.classList.add("is-marquee");
			// Travel exactly one rendered copy so the end pause starts
			// with the duplicated title aligned to the label edge.
			const cycle = copy.getBoundingClientRect().width;
			// Adjust this value to change marquee speed: pixels per second.
			const marqueePixelsPerSecond = 13.5;
			// Adjust this value to change how long the title pauses at each end.
			const pauseForMS = 1500;
			const moveMS = Math.round((cycle / marqueePixelsPerSecond) * 1000);
			const durationMS = moveMS + pauseForMS * 2;
			if (!window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
				inner.animate(
					[
						{ transform: "translateX(0)", offset: 0 },
						{ transform: "translateX(0)", offset: pauseForMS / durationMS },
						{ transform: `translateX(-${cycle}px)`, offset: (pauseForMS + moveMS) / durationMS },
						{ transform: `translateX(-${cycle}px)`, offset: 1 },
					],
					{ duration: durationMS, easing: "linear", iterations: Infinity }
				);
			}
		}
	});
}

export function renderNext(nextEl, tracks, lastQueueSig) {
	const all = tracks || [];
	const sig = all.map((track) => trackKey(track) + "\0" + artKey(track)).join("|") + ":" + all.length;
	if (sig === lastQueueSig && nextEl.childElementCount) {
		return lastQueueSig;
	}
	const next = all.slice(0, 5);
	const extra = all.length - next.length;
	const first = {};
	for (const node of nextEl.children) {
		first[node.dataset.key] = node.getBoundingClientRect();
	}

	const slots = next.map((track) => {
		const slot = document.createElement("div");
		slot.className = "slot";
		slot.dataset.key = trackKey(track);
		const tile = document.createElement("div");
		tile.className = "tile";
		setCover(tile, artSrc(track), track.title || "", artKey(track));
		const label = document.createElement("div");
		label.className = "tile-title";
		fillTileTitle(label, track.title || "");
		slot.append(tile, label);
		return slot;
	});
	if (extra > 0) {
		const slot = document.createElement("div");
		slot.className = "slot";
		slot.dataset.key = "__more";
		const tile = document.createElement("div");
		tile.className = "tile tile-more";
		tile.textContent = "+ " + extra + " more";
		const label = document.createElement("div");
		label.className = "tile-title";
		slot.append(tile, label);
		slots.push(slot);
	}
	nextEl.replaceChildren(...slots);
	startOverflowMarquees(nextEl);

	for (const node of nextEl.children) {
		const prev = first[node.dataset.key];
		const last = node.getBoundingClientRect();
		if (!prev) {
			node.animate(
				[
					{ opacity: 0, transform: "translateX(1.5rem)" },
					{ opacity: 1, transform: "none" },
				],
				{ duration: 320, easing: "ease-out" }
			);
			continue;
		}
		const dx = prev.left - last.left;
		if (Math.abs(dx) < 1) {
			continue;
		}
		node.animate(
			[{ transform: "translateX(" + dx + "px)" }, { transform: "none" }],
			{ duration: 400, easing: "ease-out" }
		);
	}
	return sig;
}
