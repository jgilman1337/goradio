<script lang="ts">
	import type { PlayerElements } from "@/components/player/types";

	export let src: string = "";
	export let alt: string = "Album artwork";
	export let elements: PlayerElements = {};

	let cover!: HTMLDivElement;
	let artwork!: HTMLImageElement;

	$: elements.cover = cover;
	$: elements.artwork = artwork;
</script>

<div class="cover">
	<img class="metadata-artwork" src={src} {alt} hidden={!src} />
</div>
