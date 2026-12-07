package station

import (
	"fmt"
	"strings"
)

// VoteSkipStatus is the tally after one listener votes on the current song.
type VoteSkipStatus struct {
	// Votes is how many distinct listeners have voted on this song.
	Votes int
	// Listeners is the electorate. A station with nobody connected counts as one
	// so the person at the player can still reach the threshold alone.
	Listeners int
	// Required is the number of votes needed before the song skips.
	Required int
	// Voted is true when this voter is in the tally, including a repeat click.
	Voted bool
	// Skipped is true when this vote brought the song to the threshold and it advanced.
	Skipped bool
}

// votesRequired is the smallest vote count that is at least two thirds of listeners.
func votesRequired(listeners int) int {
	if listeners < 1 {
		listeners = 1
	}
	// Integer ceil of listeners * 2 / 3.
	return (listeners*2 + 2) / 3
}

// voteListenerCount is the number of people who must be represented in the tally.
func (s *Station) voteListenerCount() int {
	if s != nil && s.voteListeners != nil {
		return s.voteListeners()
	}
	if s == nil {
		return 0
	}
	return s.ListenerCount()
}

// VoteSkip records one listener's vote for the current song.
// The song advances only when at least two thirds of listeners have voted.
// A repeat vote from the same voter does not count twice.
func (s *Station) VoteSkip(voter string) (VoteSkipStatus, error) {
	if s == nil || s.Queue == nil || s.Playhead == nil {
		return VoteSkipStatus{}, fmt.Errorf("station: nothing is playing")
	}
	voter = strings.TrimSpace(voter)
	if voter == "" || len(voter) > 80 {
		return VoteSkipStatus{}, fmt.Errorf("station: voter is required")
	}
	if !s.Queue.HasCurrentSong() {
		return VoteSkipStatus{}, fmt.Errorf("station: nothing is playing")
	}

	epoch := s.Playhead.Snapshot().SongEpoch
	listeners := s.voteListenerCount()
	required := votesRequired(listeners)

	s.voteMu.Lock()
	// A new song starts a new tally.
	if s.voteEpoch != epoch || s.voters == nil {
		s.voteEpoch = epoch
		s.voters = map[string]struct{}{}
		s.voteSkipped = false
	}
	_, already := s.voters[voter]
	if !already {
		s.voters[voter] = struct{}{}
	}
	votes := len(s.voters)
	shouldSkip := !s.voteSkipped && votes >= required
	if shouldSkip {
		s.voteSkipped = true
	}
	s.voteMu.Unlock()

	status := VoteSkipStatus{
		Votes:     votes,
		Listeners: listeners,
		Required:  required,
		Voted:     true,
		Skipped:   false,
	}
	if !shouldSkip {
		s.NotifyPlayingEvent(PlayingEventVoteUpdate)
		return status, nil
	}

	before := epoch
	s.advanceAfterSong("", PlayingEventSongSkip)
	advanced := !s.Queue.HasCurrentSong()
	if s.Playhead != nil && s.Playhead.Snapshot().SongEpoch != before {
		advanced = true
	}
	// A failed advance must not lock the tally. Another vote can try again.
	if !advanced {
		s.voteMu.Lock()
		if s.voteEpoch == before {
			s.voteSkipped = false
		}
		s.voteMu.Unlock()
		s.NotifyPlayingEvent(PlayingEventVoteUpdate)
		return status, nil
	}
	status.Skipped = true
	return status, nil
}

// VoteSkipProgress is the current song's tally for now-playing snapshots.
func (s *Station) VoteSkipProgress() (votes int, required int) {
	if s == nil {
		return 0, 1
	}
	required = votesRequired(s.voteListenerCount())
	epoch := uint64(0)
	if s.Playhead != nil {
		epoch = s.Playhead.Snapshot().SongEpoch
	}
	s.voteMu.Lock()
	defer s.voteMu.Unlock()
	if s.voteEpoch == epoch {
		votes = len(s.voters)
	}
	return votes, required
}
