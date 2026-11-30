package plugin

import (
	"fmt"
	"strings"
	"time"

	"github.com/jgilman1337/goradio/pkg/util/duration"
)

// oldestFormat is the validation error for an oldest dial.
const oldestFormat = "oldest must be YYYYMMDD, YYYY-MM-DD, or a duration like 1w, 1mo, or 1y"

// OldestCutoff resolves a plugin oldest dial to YYYYMMDD for yt-dlp --dateafter.
// value may be empty, YYYYMMDD, YYYY-MM-DD, or a duration such as 1w, 1mo, or 1y.
// y and mo are calendar units and are applied apart from the fixed duration. m is minutes.
// An empty value means no lower bound: every upload date is allowed.
func OldestCutoff(value string, now time.Time) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()

	// Compact dates are eight digits and are not a duration.
	if len(value) == 8 {
		if parsed, err := time.ParseInLocation("20060102", value, loc); err == nil {
			return parsed.Format("20060102"), nil
		}
	}
	// YYYY-MM-DD and YYYY-MM-DD HH:MM:SS. Time-only strings are not a cutoff.
	if strings.Contains(value, "-") {
		parsed, err := duration.ParseDateTime(now, value)
		if err != nil {
			return "", fmt.Errorf("%s", oldestFormat)
		}
		return parsed.Format("20060102"), nil
	}

	span, err := duration.Parse(value)
	if err != nil || !span.Positive() {
		return "", fmt.Errorf("%s", oldestFormat)
	}
	return span.SubFrom(now).Format("20060102"), nil
}
