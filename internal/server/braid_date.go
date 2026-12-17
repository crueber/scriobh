package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/crueber/scriobh/internal/domain/storydate"
)

// The braid's dates: what a scene put down between two marks of the lived line is dated, and how a story date is
// written under a mark. Both are pure, so each is tested on its own.

// civilDays counts days from 0000-03-01 in the proleptic Gregorian calendar (the days-from-civil of H. Hinnant), for years
// before and after zero.
func civilDays(y, m, d int) int {
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func civilFrom(z int) (y, m, d int) {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y = yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = doy - (153*mp+2)/5 + 1
	m = mp + 3
	if m > 12 {
		m -= 12
	}
	if m <= 2 {
		y++
	}
	return
}

func floorDiv64(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// minutes is the first minute a date can mean, on one line for every year.
func brMinutes(d storydate.Date) int64 {
	m, dd := max(d.Month, 1), max(d.Day, 1)
	n := int64(civilDays(d.Year, m, dd)) * 1440
	if d.Prec == storydate.Minute {
		n += int64(d.Min)
	}
	return n
}

func brFromMinutes(n int64, p storydate.Precision) storydate.Date {
	days := floorDiv64(n, 1440)
	y, m, d := civilFrom(int(days))
	switch p {
	case storydate.Year:
		return storydate.Date{Year: y, Prec: p}
	case storydate.Month:
		return storydate.Date{Year: y, Month: m, Prec: p}
	case storydate.Day:
		return storydate.Date{Year: y, Month: m, Day: d, Prec: p}
	}
	return storydate.Date{Year: y, Month: m, Day: d, Min: int(n - days*1440), Prec: storydate.Minute}
}

// brShift moves a date one unit of its own precision (a time moves by a day), so a mark put before the first of a line
// or after its last gets a date next to it and not a long way off.
func brShift(d storydate.Date, by int) storydate.Date {
	switch d.Prec {
	case storydate.Year:
		return storydate.Date{Year: d.Year + by, Prec: storydate.Year}
	case storydate.Month:
		n := d.Year*12 + d.Month - 1 + by
		y := floorDiv(n, 12)
		return storydate.Date{Year: y, Month: n - y*12 + 1, Prec: storydate.Month}
	}
	return brFromMinutes(int64(civilDays(d.Year, d.Month, d.Day)+by)*1440, storydate.Day)
}

// brBetween says what a scene or event put down between two dated marks is dated. a and b are the marks on either side (nil at an
// end of the line). It tries the finer precision of the two neighbours first and goes finer still until the date sorts strictly
// between them, so putting something between two days gives a day and between two minutes of one day gives a minute. tie is
// true when no date can sort between (the neighbours are the same moment): the new mark takes the earlier one's date and the
// two sort by title, which the page says. ok is false for an empty line or a year the calendar cannot write.
func brBetween(a, b *storydate.Date) (d storydate.Date, tie, ok bool) {
	switch {
	case a == nil && b == nil:
		return d, false, false
	case a == nil:
		d = brShift(*b, -1)
	case b == nil:
		d = brShift(*a, 1)
	default:
		lo, hi := brMinutes(*a), brMinutes(*b)
		mid := lo + (hi-lo)/2
		found := false
		for p := max(a.Prec, b.Prec); p <= storydate.Minute; p++ {
			c := brFromMinutes(mid, p)
			if c.StartKey() > a.StartKey() && c.StartKey() < b.StartKey() {
				d, found = c, true
				break
			}
		}
		if !found {
			return *a, true, true
		}
	}
	if d.Year < -9999 || d.Year > 9999 {
		return d, false, false
	}
	return d, false, true
}

// brDate writes a story date for a mark and its sentence: "9 March 1987", "June 1989", "1998", "9 March 1987, 19:30".
func brDate(s string) string {
	d, ok := storydate.Parse(s)
	if !ok {
		return ""
	}
	y := fmt.Sprintf("%d", d.Year)
	if d.Year < 0 {
		y = fmt.Sprintf("year %d", d.Year)
	}
	switch d.Prec {
	case storydate.Month:
		return time.Month(d.Month).String() + " " + y
	case storydate.Day:
		return fmt.Sprintf("%d %s %s", d.Day, time.Month(d.Month), y)
	case storydate.Minute:
		return fmt.Sprintf("%d %s %s, %02d:%02d", d.Day, time.Month(d.Month), y, d.Min/60, d.Min%60)
	}
	return y
}

// brWrap breaks a title into at most two lines of about width letters; the second ends in an ellipsis when the rest does not fit.
func brWrap(s string, width int) []string {
	cut := func(l string) string {
		if r := []rune(l); len(r) > width {
			return strings.TrimSpace(string(r[:width-1])) + "…"
		}
		return l
	}
	words := strings.Fields(s)
	first := ""
	for i, w := range words {
		if first != "" && len([]rune(first+" "+w)) > width {
			return []string{first, cut(strings.Join(words[i:], " "))}
		}
		first = strings.TrimSpace(first + " " + w)
	}
	if first == "" {
		return nil
	}
	return []string{cut(first)}
}
