<script lang="ts">
	import {
		type PlaybackMethodPreference,
		writePlaybackMethodPreference,
	} from "@/core/player/playbackMethodPreference";
	import { getPlayerStore } from "@/stores/playerStore.svelte";

	/** Shared player state provided by the player root. */
	const playerStore = getPlayerStore();

	/** Labels shown for each stored preference value. */
	const preferenceLabels: Record<PlaybackMethodPreference, string> = {
		default: "Default (recommended)",
		mediasource: "MediaSource",
		html5: "HTML5 audio element",
	};

	/** Persists the choice and reloads the stream session on the next effect run. */
	function onPreferenceChange(event: Event): void {
		const select = event.currentTarget as HTMLSelectElement;
		const next = select.value as PlaybackMethodPreference;
		writePlaybackMethodPreference(next);
		playerStore.playbackMethodPreference = next;
	}
</script>

<details class="playback-settings">
	<summary>Playback</summary>
	<label class="field">
		<span class="label">Playback method</span>
		<select
			value={playerStore.playbackMethodPreference}
			onchange={onPreferenceChange}
			aria-label="Playback method"
		>
			{#each Object.entries(preferenceLabels) as [value, label] (value)}
				<option value={value}>{label}</option>
			{/each}
		</select>
	</label>
	<p class="hint">Changing this reloads the stream. Press play again if audio stops.</p>
</details>

<style>
	.playback-settings {
		margin-top: 1.25rem;
		color: var(--player-muted);
		font-size: 0.8rem;
	}

	.playback-settings summary {
		cursor: pointer;
		letter-spacing: 0.04em;
		text-transform: uppercase;
	}

	.field {
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
		margin-top: 0.75rem;
	}

	.label {
		color: var(--player-text);
		font-weight: 600;
	}

	select {
		--field-inset: 0.55rem;
		cursor: pointer;
		max-width: 100%;
		padding: 0.45rem calc(var(--field-inset) + 1rem + var(--field-inset)) 0.45rem var(--field-inset);
		border: 1px solid rgb(255 255 255 / 12%);
		border-radius: 0.35rem;
		appearance: none;
		background-color: var(--player-bg);
		background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='8' viewBox='0 0 12 8'%3E%3Cpath fill='%23f3f3f3' d='M1 1.5 6 6.5 11 1.5'/%3E%3C/svg%3E");
		background-repeat: no-repeat;
		background-position: right var(--field-inset) center;
		color: var(--player-text);
		font: inherit;
	}

	select :global(option) {
		cursor: pointer;
	}

	.hint {
		margin: 0.6rem 0 0;
		line-height: 1.4;
	}
</style>