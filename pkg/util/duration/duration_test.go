package duration_test

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/util/duration"
)

// TestParseCalendarUnits checks years, months, and mixed fixed units.
func TestParseCalendarUnits(t *testing.T) {
	now := time.Date(2026, 3, 15, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		input string
		want  string
	}{
		{input: "1y", want: "2025-03-15"},
		{input: "1mo", want: "2026-02-15"},
		{input: "1y2mo", want: "2025-01-15"},
		{input: "2mo3d", want: "2026-01-12"},
		{input: "1y1w", want: "2025-03-08"},
		{input: "14mo", want: "2025-01-15"},
		{input: "1m", want: "2026-03-15"},
	}
	for _, test := range tests {
		span, err := duration.Parse(test.input)
		if err != nil {
			t.Fatalf("parse %q: %v", test.input, err)
		}
		got := span.SubFrom(now).Format("2006-01-02")
		if got != test.want {
			t.Fatalf("%s -> %s, want %s", test.input, got, test.want)
		}
	}
}

// TestMonthStaysCalendar checks that a month is counted apart from the fixed duration.
func TestMonthStaysCalendar(t *testing.T) {
	now := time.Date(2026, 3, 15, 15, 0, 0, 0, time.UTC)
	span, err := duration.Parse("1y2mo3d")
	if err != nil {
		t.Fatal(err)
	}
	if span.Years != 1 || span.Months != 2 || span.Fixed != 3*duration.Day {
		t.Fatalf("span = %+v", span)
	}
	got := span.SubFrom(now)
	want := now.AddDate(-1, -2, 0).Add(-3 * duration.Day)
	if !got.Equal(want) {
		t.Fatalf("cutoff = %s, want %s", got, want)
	}
}

// TestParseKeepsWeeksAndDays checks the fixed units carried over from fortio.
func TestParseKeepsWeeksAndDays(t *testing.T) {
	span, err := duration.Parse("1w2d")
	if err != nil {
		t.Fatal(err)
	}
	if span.Fixed != 9*24*time.Hour || span.Years != 0 || span.Months != 0 {
		t.Fatalf("span = %+v", span)
	}
}

// TestParseRejectsFractionalCalendarUnits rejects 1.5y and 1.5mo.
func TestParseRejectsFractionalCalendarUnits(t *testing.T) {
	for _, input := range []string{"1.5y", "1.5mo", "y", "mo", "soon"} {
		if _, err := duration.Parse(input); err == nil {
			t.Fatalf("expected %q to fail", input)
		}
	}
}

// TestParseDateTimeReadsADate checks the YYYY-MM-DD form used by oldest.
func TestParseDateTimeReadsADate(t *testing.T) {
	now := time.Date(2026, 3, 15, 15, 0, 0, 0, time.UTC)
	got, err := duration.ParseDateTime(now, "2020-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if got.Format("20060102") != "20200101" {
		t.Fatalf("date = %s", got)
	}
}
