package stations_test

// stripICYAudio removes Icecast in-band metadata from wire bytes, returning
// audio payload and how many metadata blocks were skipped. priorAudio is the
// number of audio bytes already demuxed on this connection so Icy-Metaint
// alignment stays correct across reads.
func stripICYAudio(p []byte, metaInt int, priorAudio int) (audio []byte, metaBlocks int) {
	out := make([]byte, 0, len(p))
	count := priorAudio % metaInt
	for len(p) > 0 {
		room := metaInt - count
		if room <= 0 {
			if len(p) < 1 {
				break
			}
			skip := 1 + int(p[0])*16
			if len(p) < skip {
				break
			}
			p = p[skip:]
			count = 0
			metaBlocks++
			continue
		}
		n := len(p)
		if n > room {
			n = room
		}
		out = append(out, p[:n]...)
		count += n
		p = p[n:]
		if count >= metaInt && len(p) > 0 {
			if len(p) < 1 {
				break
			}
			skip := 1 + int(p[0])*16
			if len(p) < skip {
				break
			}
			p = p[skip:]
			count = 0
			metaBlocks++
		}
	}
	return out, metaBlocks
}
