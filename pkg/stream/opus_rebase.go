package stream

import (
	"encoding/binary"

	"github.com/mccoyst/ogg"
)

// opusJoinClock remaps Ogg granule positions for one HTTP listener.
//
// FFmpeg counts granules from the start of the current encode. A late joiner
// therefore receives audio pages whose timestamps are already tens of seconds
// in. HTML5 and MediaSource keep currentTime at 0 and wait for data at t=0
// that never arrives, so IcecastMetadataPlayer.play() hangs until a song
// boundary or a browser heuristic finally starts playback.
//
// Each /listen connection subtracts the first nonzero granule of the current
// logical bitstream so a late joiner's timeline starts near zero. Connected
// listeners keep one continuous granule timeline across song boundaries: a new
// BOS page only resets the per-stream origin, not the cumulative base.
type opusJoinClock struct {
	// origin is the first nonzero granule of the current logical bitstream.
	origin uint64
	// set is true after origin is captured from an audio page.
	set bool
	// base is added to every rebased granule so song N+1 continues after song N
	// on the same /listen body instead of snapping back to t=0.
	base uint64
	// lastRebased is the highest rebased granule written on this connection.
	lastRebased uint64
}

// rebaseOpusGranules rewrites complete Ogg pages in buf so this listener's
// media clock starts at zero. Incomplete trailing bytes are copied unchanged.
func rebaseOpusGranules(buf []byte, clock *opusJoinClock) []byte {
	// Nothing to remap without pages or per-connection state.
	if len(buf) == 0 || clock == nil {
		return buf
	}

	out := make([]byte, 0, len(buf))
	rest := buf
	// Walk each complete Ogg page; a truncated tail is flushed as-is.
	for len(rest) > 0 {
		in := &sliceReader{b: rest}
		page, err := ogg.NewDecoder(in).Decode()
		// An incomplete capture must wait for the next TCP write.
		if isIncompleteOgg(err) {
			out = append(out, rest...)
			return out
		}
		// Skip one junk byte and hunt for the next OggS, matching Feed.
		if err != nil {
			out = append(out, rest[0])
			rest = rest[1:]
			continue
		}

		raw := append([]byte(nil), rest[:in.n]...)
		rest = rest[in.n:]

		// Per-song EOS must not reach the browser on a live /listen body.
		if page.Type&ogg.EOS != 0 && page.Type&ogg.BOS == 0 {
			if !oggPageHasPayload(page) {
				continue
			}
			raw = clearOggEOS(raw)
		}

		// Next logical bitstream (song change): continue the granule timeline by
		// adding raw encoder granules to the previous song's end position.
		if page.Type&ogg.BOS != 0 {
			if clock.set {
				clock.base = clock.lastRebased
				clock.origin = 0
				// set stays true: audio pages use base+granule until a late join.
			} else {
				clock.origin = 0
				clock.set = false
			}
			out = append(out, raw...)
			continue
		}

		// Identification and comment pages stay at granule 0.
		if page.Granule <= 0 {
			out = append(out, raw...)
			continue
		}

		granule := uint64(page.Granule)
		// Connected listeners after a song boundary: FFmpeg granules restart near
		// zero, so add them to the previous song's end position instead of
		// subtracting a new origin (which would duplicate the last granule).
		if clock.origin == 0 && clock.set && clock.base > 0 {
			granule = clock.base + granule
		} else {
			// Late joiners subtract the first audio granule they see.
			if !clock.set {
				clock.origin = granule
				clock.set = true
			}
			if granule >= clock.origin {
				granule -= clock.origin
			} else {
				clock.origin = uint64(page.Granule)
				granule = 0
			}
			granule += clock.base
		}
		if granule > clock.lastRebased {
			clock.lastRebased = granule
		}

		out = append(out, patchOggGranule(raw, granule)...)
	}
	return out
}

// patchOggGranule writes granule into an already-framed page and refreshes CRC.
func patchOggGranule(page []byte, granule uint64) []byte {
	// A truncated header cannot be checksummed; leave the bytes alone.
	if len(page) < 27 {
		return page
	}
	out := append([]byte(nil), page...)
	binary.LittleEndian.PutUint64(out[6:14], granule)
	out[22], out[23], out[24], out[25] = 0, 0, 0, 0
	binary.LittleEndian.PutUint32(out[22:26], oggCRC(out))
	return out
}
