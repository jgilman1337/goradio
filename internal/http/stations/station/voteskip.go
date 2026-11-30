package station

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// voteSkipRequest is the body of POST /stations/{id}/voteskip.
type voteSkipRequest struct {
	// Voter identifies the browser. One voter counts once per song.
	Voter string `json:"voter"`
}

// voteSkipResponse is the now-playing snapshot plus the result of this vote.
type voteSkipResponse struct {
	PlayingResponse
	// Voted is true when this voter is counted for the song that was current.
	Voted bool `json:"voted"`
	// Skipped is true when this vote reached two thirds and the song advanced.
	Skipped bool `json:"skipped"`
}

// ServeVoteSkip records one listener vote and skips the song at a two-thirds majority.
func (h *Handler) ServeVoteSkip(w http.ResponseWriter, r *http.Request) {
	stationID := chi.URLParam(r, "id")
	if stationID == "" {
		stationID = stationIDFromPath(r.URL.Path)
	}
	current, ok := h.store.Get(stationID)
	if !ok || current == nil {
		http.NotFound(w, r)
		return
	}

	var body voteSkipRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	if err := decoder.Decode(&body); err != nil {
		http.Error(w, "invalid vote", http.StatusBadRequest)
		return
	}
	status, err := current.VoteSkip(body.Voter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	response := voteSkipResponse{
		PlayingResponse: NewPlayingResponse(current),
		Voted:           status.Voted,
		Skipped:         status.Skipped,
	}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "failed to encode vote", http.StatusInternalServerError)
	}
}
