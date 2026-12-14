import {
	GoradioPlayer,
	initGoradioPlayer,
	readPlaybackMethodPreference,
	writePlaybackMethodPreference,
} from "./main";

/**
 * Browser global exposed by the standalone player SDK bundle.
 */
const playerSDK = {
	GoradioPlayer,
	initGoradioPlayer,
	readPlaybackMethodPreference,
	writePlaybackMethodPreference,
};

Object.assign(globalThis, {
	GoradioPlayer,
	initGoradioPlayer,
	playerSDK,
	readPlaybackMethodPreference,
	writePlaybackMethodPreference,
});

export {
	GoradioPlayer,
	initGoradioPlayer,
	readPlaybackMethodPreference,
	writePlaybackMethodPreference,
};
