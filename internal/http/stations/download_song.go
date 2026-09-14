package stations

import (
	"mime"
	"net/http"
	"os"
	"path/filepath"

	"github.com/jgilman1337/goradio/internal/queue"
)

// ServeDownloadSong writes the currently playing library file as an attachment
// on GET /stations/{id}/download. This is the source file on disk, not the
// transcoded /listen stream.
func (h *Handler) ServeDownloadSong(w http.ResponseWriter, r *http.Request) {
	current, ok := h.stationByID(w, r)
	if !ok {
		return
	}

	// Unknown ID is already 404. A station without a manifest or queue is not
	// ready to serve a library file.
	if current.Manifest == nil || current.Queue == nil {
		http.NotFound(w, r)
		return
	}

	song := current.Queue.Current()
	if song == nil {
		// The station is loaded but the playhead has no current track.
		http.Error(w, "the station is not playing a song", http.StatusNotFound)
		return
	}

	path := songDownloadPath(song)
	if path == "" {
		// Tests can install a song with no Path or Filename; refuse rather than
		// handing ServeContent an empty name.
		http.NotFound(w, r)
		return
	}

	file, err := os.Open(path)
	if err != nil {
		// The queued path is stale or was never a real file.
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.IsDir() {
		// Directories must not be listed; ServeFile would treat them as indexes.
		http.NotFound(w, r)
		return
	}

	name := songDownloadName(song, path)
	w.Header().Set("Content-Disposition", contentDispositionAttachment(name))
	http.ServeContent(w, r, name, info.ModTime(), file)
}

// songDownloadPath is the filesystem path of the library file to send.
func songDownloadPath(song *queue.Song) string {
	if song == nil {
		return ""
	}
	if song.Path != "" {
		return song.Path
	}
	// Tests sometimes set only Filename; treat it as the identity path.
	return song.Filename
}

// songDownloadName is the base name browsers should save the attachment as.
func songDownloadName(song *queue.Song, path string) string {
	if song != nil && song.Filename != "" {
		return filepath.Base(song.Filename)
	}
	return filepath.Base(path)
}

// contentDispositionAttachment builds a Content-Disposition value that asks
// the browser to save the file instead of playing it inline.
func contentDispositionAttachment(filename string) string {
	if filename == "" {
		return "attachment"
	}
	// mime.FormatMediaType RFC-encodes quotes, spaces, and non-ASCII names.
	value := mime.FormatMediaType("attachment", map[string]string{
		"filename": filename,
	})
	if value == "" {
		return "attachment"
	}
	return value
}
