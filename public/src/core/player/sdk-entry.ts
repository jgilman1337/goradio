import { GoradioPlayer, initGoradioPlayer } from "./main";

/**
 * Browser global exposed by the standalone player SDK bundle.
 */
const playerSDK = {
	GoradioPlayer,
	initGoradioPlayer,
};

Object.assign(globalThis, { GoradioPlayer, initGoradioPlayer, playerSDK });

export { GoradioPlayer, initGoradioPlayer };
