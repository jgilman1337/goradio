import type { PlayerPresentation } from "@/core/player/types";

/**
 * Track metadata exposed by a player adapter.
 */
export interface PlayerTrack {
	title?: string;
	artist?: string;
}

/**
 * Visible playback lifecycle state.
 */
export type PlayerState = "idle" | "buffering" | "playing" | "paused";

/**
 * Empty presentation used before the playback session publishes a snapshot.
 */
export const emptyPlayerPresentation = (): PlayerPresentation => ({
	title: "",
	byline: "",
	artworkSrc: "",
	artworkHidden: true,
	buffering: false,
	elapsed: "--:--",
	duration: "--:--",
	progressRatio: 0,
	listeningTime: "00:00.0",
	lag: "0.0s",
	buffer: "0.0s",
	lagDebug: "",
	metadataText: "",
	streamMetadata: [],
	queue: [],
	extraQueueCount: 0,
});
