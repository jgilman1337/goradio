// Package duration parses relative ages and calendar dates.
//
// The parser is derived from fortio.org/duration (Apache-2.0).
// Years (y) and months (mo) are calendar units and are kept apart from the
// fixed units. Minutes stay m. A week is 7 days and a day is 24 hours.
package duration

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	// Day is 24 hours, including across daylight-saving changes.
	Day = 24 * time.Hour
	// Week is 7 days.
	Week = 7 * Day
)

// ErrDateTimeParsing is returned when a string is not a supported date or time.
var ErrDateTimeParsing = errors.New("expecting one of YYYY-MM-DD HH:MM:SS, YYYY-MM-DD, HH:MM:SS, or H:MM am/pm")

// Span is a relative age with two independent parts.
// Years and months follow the calendar. Fixed is a duration of weeks, days, and smaller units.
type Span struct {
	// Years is a whole number of calendar years.
	Years int
	// Months is a whole number of calendar months.
	Months int
	// Fixed is the weeks, days, hours, and smaller units.
	Fixed time.Duration
	// negative is set when the whole span has a leading minus.
	negative bool
}

// Positive reports whether the span moves a cutoff into the past.
func (s Span) Positive() bool {
	// A leading minus is a future offset, not an age.
	if s.negative {
		return false
	}
	return s.Years > 0 || s.Months > 0 || s.Fixed > 0
}

// SubFrom returns the instant this age before now.
// Calendar years and months are applied with time.AddDate, then the fixed duration.
// AddDate normalizes days that do not exist, so one month before March 31 is not always the last day of February.
func (s Span) SubFrom(now time.Time) time.Time {
	years := s.Years
	months := s.Months
	fixed := s.Fixed
	// A leading minus measures forward from now.
	if s.negative {
		return now.AddDate(years, months, 0).Add(fixed)
	}
	return now.AddDate(-years, -months, 0).Add(-fixed)
}

// Parse reads a duration such as 1y2mo, 1w2d, or 36h.
// y and mo are counted as calendar units. Every other unit is added to Span.Fixed.
// Years and months must be whole numbers. Units may be combined in any order.
func Parse(s string) (Span, error) {
	orig := s
	s = strings.TrimSpace(s)
	// A bare zero is an empty age.
	if s == "0" || s == "-0" || s == "" {
		return Span{}, nil
	}

	neg := false
	// The sign applies to the whole span, as in -1y2d.
	if strings.HasPrefix(s, "-") {
		neg = true
		s = strings.TrimPrefix(s, "-")
	}

	var span Span
	span.negative = neg
	var fixed time.Duration
	smallest := Week
	hasDecimal := false
	// Each pass consumes one number and the unit that follows it.
	for s != "" {
		// Spaces and tabs may separate units, as in "1y 2mo".
		for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
			s = s[1:]
		}
		// A trailing separator is not another unit.
		if s == "" {
			break
		}

		i := 0
		numberHasDecimal := false
		// The number runs until the first character that is not a digit or a dot.
		for i < len(s) && isNumberChar(s[i]) {
			if s[i] == '.' {
				numberHasDecimal = true
				hasDecimal = true
			}
			i++
		}
		// A unit with no number is not a duration.
		if i == 0 {
			return Span{}, fmt.Errorf("invalid duration %s", orig)
		}
		num := s[:i]
		s = s[i:]

		j := 0
		// The unit runs until the next number or separator.
		for j < len(s) && !isNumberChar(s[j]) && s[j] != ' ' && s[j] != '\t' {
			j++
		}
		// A number with no unit is not a duration.
		if j == 0 {
			return Span{}, fmt.Errorf("missing unit in duration %s", orig)
		}
		unit := s[:j]
		s = s[j:]

		// Calendar units never enter the fixed-duration total.
		if isCalendarUnit(unit) {
			if err := addCalendar(&span, unit, num, numberHasDecimal, orig); err != nil {
				return Span{}, err
			}
			continue
		}

		value, err := strconv.ParseFloat(num, 64)
		if err != nil || value < 0 {
			return Span{}, fmt.Errorf("invalid duration %s", orig)
		}
		mult, ok := fixedUnit(unit)
		if !ok {
			return Span{}, fmt.Errorf("unknown unit %s in duration %s", unit, orig)
		}
		if mult < smallest {
			smallest = mult
		}
		fixed += time.Duration(value * float64(mult))
	}

	// Whole-number fixed units are rounded to the smallest unit so float math does not leave stray nanoseconds.
	if !hasDecimal {
		fixed = fixed.Round(smallest)
	}
	span.Fixed = fixed
	return span, nil
}

// isCalendarUnit reports whether unit is a year or a month.
func isCalendarUnit(unit string) bool {
	return unit == "y" || unit == "mo"
}

// addCalendar counts one whole year or month onto span.
func addCalendar(span *Span, unit string, num string, fractional bool, orig string) error {
	// A fraction such as 1.5y has no single calendar length.
	if fractional {
		return fmt.Errorf("years and months must be whole numbers in duration %s", orig)
	}
	count, err := strconv.Atoi(num)
	if err != nil || count < 0 {
		return fmt.Errorf("invalid duration %s", orig)
	}
	if unit == "y" {
		span.Years += count
		return nil
	}
	span.Months += count
	return nil
}

// fixedUnit returns the duration of one fixed unit.
// Years and months are absent here because their length changes with the calendar.
func fixedUnit(unit string) (time.Duration, bool) {
	switch unit {
	case "ns":
		return time.Nanosecond, true
	case "us", "µs":
		return time.Microsecond, true
	case "ms":
		return time.Millisecond, true
	case "s":
		return time.Second, true
	case "m":
		return time.Minute, true
	case "h":
		return time.Hour, true
	case "d":
		return Day, true
	case "w":
		return Week, true
	default:
		return 0, false
	}
}

// isNumberChar reports whether c can appear inside a duration number.
func isNumberChar(c byte) bool {
	return (c >= '0' && c <= '9') || c == '.'
}

// ParseDateTime parses a date or time measured in now's location.
// Accepted forms are YYYY-MM-DD HH:MM:SS, YYYY-MM-DD, HH:MM:SS, and H:MM AM/PM.
// A missing time is midnight. A missing date is the next occurrence of that clock time.
func ParseDateTime(now time.Time, s string) (time.Time, error) {
	loc := now.Location()
	parsed, err := time.ParseInLocation(time.DateTime, s, loc)
	if err == nil {
		return parsed, nil
	}
	parsed, err = time.ParseInLocation(time.DateOnly, s, loc)
	if err == nil {
		return parsed, nil
	}
	parsed, err = time.ParseInLocation(time.TimeOnly, s, loc)
	if err == nil {
		return nextClock(now, parsed), nil
	}
	kitchen := strings.ToUpper(strings.ReplaceAll(s, " ", ""))
	parsed, err = time.ParseInLocation(time.Kitchen, kitchen, loc)
	if err == nil {
		return nextClock(now, parsed), nil
	}
	return time.Time{}, ErrDateTimeParsing
}

// nextClock returns the next occurrence of clock's time of day, from now onward.
// Around a daylight-saving change the gap may be 23 or 25 hours.
func nextClock(now, clock time.Time) time.Time {
	hour := clock.Hour()
	candidate := time.Date(now.Year(), now.Month(), now.Day(), hour, clock.Minute(), clock.Second(), clock.Nanosecond(), now.Location())
	// A clock time that has already passed today is tomorrow.
	if !candidate.Before(now) {
		return candidate
	}
	candidate = candidate.Add(24 * time.Hour)
	// A spring-forward or fall-back day can shift the hour. Put the clock hour back.
	if candidate.Hour() < hour {
		candidate = candidate.Add(time.Hour)
	} else if candidate.Hour() > hour {
		candidate = candidate.Add(-time.Hour)
	}
	return candidate
}
