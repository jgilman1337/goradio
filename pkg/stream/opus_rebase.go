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
// Each /listen connection subtracts the first nonzero granule it sees so the
// media timeline starts near zero. A new BOS page (next song) resets the
// origin so the following encode is not shifted by the previous song.
type opusJoinClock struct {
	// origin is the first nonzero granule sent to this client.
	origin uint64
	// set is true after origin is captured from an audio page.
	set bool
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

		// Next logical bitstream (song change): start a new origin.
		if page.Type&ogg.BOS != 0 {
			clock.origin = 0
			clock.set = false
			out = append(out, raw...)
			continue
		}

		// Identification and comment pages stay at granule 0.
		if page.Granule <= 0 {
			out = append(out, raw...)
			continue
		}

		granule := uint64(page.Granule)
		// First audio page this client has seen becomes time zero.
		if !clock.set {
			clock.origin = granule
			clock.set = true
		}
		// Subtract the join origin so MSE/HTML5 can play immediately.
		if granule >= clock.origin {
			granule -= clock.origin
		} else {
			// Granule went backwards without BOS; treat this as a new origin.
			clock.origin = uint64(page.Granule)
			granule = 0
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
