package diagram

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	yearWhenUnwritten   = 2000
	mondayWhenUnwritten = 3
)

var dateTokens = []string{"YYYY", "MMMM", "DDDD", "dddd", "MMM", "DDD", "ddd", "SSS", "YY", "MM", "DD", "Do", "dd", "HH", "hh", "mm", "ss", "SS", "ZZ",
	"M", "D", "d", "H", "h", "m", "s", "S", "Z", "A", "a", "Q"}

var isoDateFormats = []string{"YYYY-MM-DD", "YYYY-MM-DDTHH:mm", "YYYY-MM-DDTHH:mm:ss", "YYYY-MM-DD HH:mm", "YYYY-MM-DD HH:mm:ss"}

func leadingDigits(s string, least, most int) (value int, rest string, ok bool) {
	i := 0
	for ; i < most && i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		value = value*10 + int(s[i]-'0')
	}
	return value, s[i:], i >= least
}

func leadingLetters(s string) (letters, rest string) {
	i := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	if i < 0 {
		i = len(s)
	}
	return s[:i], s[i:]
}

func leadingZone(s string) (secondsEast int, rest string, ok bool) {
	if rest, ok := strings.CutPrefix(s, "Z"); ok {
		return 0, rest, true
	}
	if s == "" || s[0] != '+' && s[0] != '-' {
		return 0, s, false
	}
	hours, rest, ok := leadingDigits(s[1:], 2, 2)
	minutes, afterMinutes, hasMinutes := leadingDigits(strings.TrimPrefix(rest, ":"), 2, 2)
	if hasMinutes {
		rest = afterMinutes
	} else {
		minutes = 0
	}
	secondsEast = (hours*60 + minutes) * 60
	if s[0] == '-' {
		secondsEast = -secondsEast
	}
	return secondsEast, rest, ok
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func monthNamed(name string) (int, bool) {
	for m := time.January; m <= time.December && len(name) >= 3; m++ {
		if full := m.String(); strings.EqualFold(name, full) || strings.EqualFold(name, full[:3]) {
			return int(m), true
		}
	}
	return 0, false
}

type dateParts struct {
	year, month, day, dayOfYear          int
	hour, minute, second, nanos, seconds int
	halfDay                              string
	hasYear                              bool
}

func (p *dateParts) read(token, s string) (rest string, ok bool) {
	switch token {
	case "YYYY":
		p.hasYear = true
		p.year, s, ok = leadingDigits(s, 4, 4)
	case "YY":
		p.hasYear = true
		p.year, s, ok = leadingDigits(s, 2, 2)
		if p.year += 2000; p.year > 2068 {
			p.year -= 100
		}
	case "Q":
		var quarter int
		quarter, s, ok = leadingDigits(s, 1, 1)
		ok = ok && quarter >= 1 && quarter <= 4
		p.month = (quarter-1)*3 + 1
	case "M", "MM":
		p.month, s, ok = leadingDigits(s, 1, 2)
		ok = ok && p.month >= 1
	case "MMM", "MMMM":
		var name string
		name, s = leadingLetters(s)
		p.month, ok = monthNamed(name)
	case "D", "DD":
		p.day, s, ok = leadingDigits(s, 1, 2)
		ok = ok && p.day >= 1
	case "Do":
		p.day, s, ok = leadingDigits(s, 1, 2)
		if ok = ok && p.day >= 1 && len(s) >= 2; ok {
			s = s[2:]
		}
	case "DDD", "DDDD":
		p.dayOfYear, s, ok = leadingDigits(s, 1, 3)
		ok = ok && p.dayOfYear >= 1 && p.dayOfYear <= 366
	case "d", "dd", "ddd", "dddd":
		var name string
		name, s = leadingLetters(s)
		ok = name != ""
	case "H", "HH", "h", "hh":
		p.hour, s, ok = leadingDigits(s, 1, 2)
	case "m", "mm":
		p.minute, s, ok = leadingDigits(s, 1, 2)
	case "s", "ss":
		p.second, s, ok = leadingDigits(s, 1, 2)
	case "S", "SS", "SSS":
		p.nanos, s, ok = leadingDigits(s, len(token), len(token))
		p.nanos *= int(math.Pow10(9 - len(token)))
	case "A", "a":
		if ok = len(s) >= 2; ok {
			p.halfDay, s = strings.ToLower(s[:2]), s[2:]
			ok = p.halfDay == "am" || p.halfDay == "pm"
		}
	case "Z", "ZZ":
		p.seconds, s, ok = leadingZone(s)
	}
	return s, ok
}

func (p *dateParts) time() (time.Time, bool) {
	year, month, day, hour := yearWhenUnwritten, max(p.month, 1), p.day, p.hour
	if p.hasYear {
		year = p.year
	}
	if p.halfDay != "" {
		if hour < 1 || hour > 12 {
			return time.Time{}, false
		}
		if hour %= 12; p.halfDay == "pm" {
			hour += 12
		}
	}
	if day == 0 {
		day = 1
		if !p.hasYear && p.month == 0 && p.dayOfYear == 0 {
			day = mondayWhenUnwritten
		}
	}
	if month > 12 || day > daysIn(year, time.Month(month)) || hour > 23 || p.minute > 59 || p.second > 59 {
		return time.Time{}, false
	}
	if p.dayOfYear > 0 {
		month, day = 1, p.dayOfYear
	}
	t := time.Date(year, time.Month(month), day, hour, p.minute, p.second, p.nanos, time.UTC).Add(-time.Duration(p.seconds) * time.Second)
	return t, inRange(t)
}

func readDate(s, format string) (time.Time, bool) {
	if format == "X" || format == "x" {
		return readTimestamp(s, format == "X")
	}
	var parts dateParts
	ok := true
	for format != "" && ok {
		if j := strings.IndexByte(format, ']'); format[0] == '[' && j > 0 {
			s, ok = strings.CutPrefix(s, format[1:j])
			format = format[j+1:]
		} else if token := leadingDateToken(format); token != "" {
			s, ok = parts.read(token, s)
			format = format[len(token):]
		} else {
			if ok = s != "" && s[0] == format[0]; ok {
				s, format = s[1:], format[1:]
			}
		}
	}
	if !ok || s != "" {
		return time.Time{}, false
	}
	return parts.time()
}

func leadingDateToken(format string) string {
	for _, t := range dateTokens {
		if strings.HasPrefix(format, t) {
			return t
		}
	}
	return ""
}

func readTimestamp(s string, inSeconds bool) (time.Time, bool) {
	v, ok := finiteNumber(s)
	if !inSeconds {
		v /= 1000
	}
	if !ok || v < 0 || v > 2.5e11 {
		return time.Time{}, false
	}
	return time.UnixMilli(int64(math.Round(v * 1000))).UTC(), true
}

func inRange(t time.Time) bool { return t.Year() >= 0 && t.Year() <= 9999 }

func readISO(s string) (time.Time, bool) {
	for _, f := range isoDateFormats {
		if t, ok := readDate(s, f); ok {
			return t, true
		}
	}
	return time.Time{}, false
}

func splitLength(s string) (n float64, unit string, ok bool) {
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	digits, unit := s[:i], s[i:]
	if digits == "" || digits[0] == '.' || digits[i-1] == '.' || strings.Count(digits, ".") > 1 {
		return 0, "", false
	}
	switch unit {
	case "ms", "s", "m", "h", "d", "w", "M", "y":
		n, ok = finiteNumber(digits)
	}
	return n, unit, ok
}

func addMonthsClamped(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	return first.AddDate(0, 0, min(t.Day(), daysIn(first.Year(), first.Month()))-1)
}

func addLength(t time.Time, s string) (time.Time, bool) {
	n, unit, ok := splitLength(s)
	if !ok || n > 1e12 {
		return t, false
	}
	var millisEach float64
	switch unit {
	case "ms":
		millisEach = 1
	case "s":
		millisEach = 1000
	case "m":
		millisEach = 60e3
	case "h":
		millisEach = 3600e3
	}
	switch {
	case millisEach > 0 && n*millisEach < 4e14:
		t = time.UnixMilli(t.UnixMilli() + int64(math.Round(n*millisEach))).UTC()
	case unit == "d" && n < 4e6:
		t = t.AddDate(0, 0, int(math.Round(n)))
	case unit == "w" && n < 6e5:
		t = t.AddDate(0, 0, int(math.Round(n*7)))
	case unit == "M" && n < 120000:
		t = addMonthsClamped(t, int(n))
	case unit == "y" && n < 10000:
		t = addMonthsClamped(t, int(n*12))
	default:
		return t, false
	}
	return t, inRange(t)
}

func d3Format(spec string, t time.Time) string {
	b := make([]byte, 0, 32)
	for i := 0; i < len(spec) && len(b) < 200; i++ {
		if spec[i] != '%' || i+1 == len(spec) {
			b = append(b, spec[i])
			continue
		}
		i++
		pad := byte('0')
		switch p := spec[i]; {
		case (p == '-' || p == '_' || p == '0') && i+1 < len(spec):
			if i++; p == '-' {
				pad = 0
			} else if p == '_' {
				pad = ' '
			}
		case p == 'e':
			pad = ' '
		}
		b = appendDirective(b, spec[i], pad, t)
	}
	return string(b)
}

func appendPadded(b []byte, v, width int, pad byte) []byte {
	digits := 1
	for n := v; n >= 10; n /= 10 {
		digits++
	}
	for ; pad != 0 && digits < width; digits++ {
		b = append(b, pad)
	}
	return strconv.AppendInt(b, int64(v), 10)
}

func weekOfYearStarting(first time.Weekday, t time.Time) int {
	return (t.YearDay() + 6 - (int(t.Weekday())-int(first)+7)%7) / 7
}

func appendDirective(b []byte, directive, pad byte, t time.Time) []byte {
	switch directive {
	case 'a':
		return t.AppendFormat(b, "Mon")
	case 'A':
		return t.AppendFormat(b, "Monday")
	case 'b':
		return t.AppendFormat(b, "Jan")
	case 'B':
		return t.AppendFormat(b, "January")
	case 'c':
		return t.AppendFormat(b, "Mon Jan _2 15:04:05 2006")
	case 'p':
		return t.AppendFormat(b, "PM")
	case 'x':
		return t.AppendFormat(b, "01/02/2006")
	case 'X':
		return t.AppendFormat(b, "15:04:05")
	case 'd', 'e':
		return appendPadded(b, t.Day(), 2, pad)
	case 'H':
		return appendPadded(b, t.Hour(), 2, pad)
	case 'I':
		return appendPadded(b, (t.Hour()+11)%12+1, 2, pad)
	case 'j':
		return appendPadded(b, t.YearDay(), 3, pad)
	case 'm':
		return appendPadded(b, int(t.Month()), 2, pad)
	case 'M':
		return appendPadded(b, t.Minute(), 2, pad)
	case 'L':
		return appendPadded(b, t.Nanosecond()/1e6, 3, pad)
	case 'q':
		return appendPadded(b, (int(t.Month())+2)/3, 1, pad)
	case 'Q':
		return strconv.AppendInt(b, t.UnixMilli(), 10)
	case 's':
		return strconv.AppendInt(b, t.Unix(), 10)
	case 'S':
		return appendPadded(b, t.Second(), 2, pad)
	case 'U':
		return appendPadded(b, weekOfYearStarting(time.Sunday, t), 2, pad)
	case 'W':
		return appendPadded(b, weekOfYearStarting(time.Monday, t), 2, pad)
	case 'w':
		return appendPadded(b, int(t.Weekday()), 1, pad)
	case 'y':
		return appendPadded(b, t.Year()%100, 2, pad)
	case 'Y':
		return appendPadded(b, t.Year(), 4, pad)
	case 'Z':
		return append(b, "+0000"...)
	}
	return append(b, directive)
}

type timeUnit uint8

const (
	millisecond timeUnit = iota
	second
	minute
	hour
	day
	week
	month
	year
)

var unitMillis = [...]float64{1, 1000, 60e3, 3600e3, 86400e3, 7 * 86400e3, 30.44 * 86400e3, 365.25 * 86400e3}

type interval struct {
	unit timeUnit
	n    int
}

var autoIntervals = []interval{
	{millisecond, 1}, {millisecond, 2}, {millisecond, 5}, {millisecond, 10}, {millisecond, 20}, {millisecond, 50}, {millisecond, 100}, {millisecond, 200}, {millisecond, 500},
	{second, 1}, {second, 2}, {second, 5}, {second, 10}, {second, 15}, {second, 30},
	{minute, 1}, {minute, 2}, {minute, 5}, {minute, 10}, {minute, 15}, {minute, 30},
	{hour, 1}, {hour, 2}, {hour, 3}, {hour, 6}, {hour, 12},
	{day, 1}, {day, 2}, {week, 1}, {week, 2}, {month, 1}, {month, 2}, {month, 3}, {month, 6},
	{year, 1}, {year, 2}, {year, 5}, {year, 10}, {year, 20}, {year, 25}, {year, 50}, {year, 100}, {year, 200}, {year, 500}, {year, 1000}, {year, 2000}, {year, 5000},
}

func (iv interval) millis() float64 { return unitMillis[iv.unit] * float64(iv.n) }

func positiveMod(a, b int) int { return (a%b + b) % b }

func (iv interval) floor(t time.Time, weekStart time.Weekday) time.Time {
	midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	daysSinceEpoch := int(midnight.Unix() / 86400)
	switch iv.unit {
	case millisecond, second, minute, hour:
		step := int64(iv.millis())
		ms := t.UnixMilli()
		return time.UnixMilli(ms - (ms%step+step)%step).UTC()
	case day:
		return midnight.AddDate(0, 0, -positiveMod(daysSinceEpoch, iv.n))
	case week:
		start := midnight.AddDate(0, 0, -positiveMod(int(midnight.Weekday())-int(weekStart), 7))
		return start.AddDate(0, 0, -7*positiveMod(int(start.Unix()/86400+4)/7, iv.n))
	case month:
		m := int(t.Month()) - 1
		return time.Date(t.Year(), time.Month(m-positiveMod(t.Year()*12+m, iv.n)+1), 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year()-positiveMod(t.Year(), iv.n), 1, 1, 0, 0, 0, 0, time.UTC)
}

func (iv interval) next(t time.Time) time.Time {
	switch iv.unit {
	case day:
		return t.AddDate(0, 0, iv.n)
	case week:
		return t.AddDate(0, 0, 7*iv.n)
	case month:
		return t.AddDate(0, iv.n, 0)
	case year:
		return t.AddDate(iv.n, 0, 0)
	}
	return time.UnixMilli(t.UnixMilli() + int64(iv.millis())).UTC()
}

func (iv interval) ticks(lo, hi time.Time, weekStart time.Weekday, limit int) []time.Time {
	t := iv.floor(lo, weekStart)
	if t.Before(lo) {
		t = iv.next(t)
	}
	out := make([]time.Time, 0, 16)
	for ; !t.After(hi) && len(out) < limit && inRange(t); t = iv.next(t) {
		out = append(out, t)
	}
	return out
}

func (iv interval) tickLayout() string {
	return [...]string{"05.000", "15:04:05", "15:04", "15:04", "02", "02", "Jan", "2006"}[iv.unit]
}

func (iv interval) surroundingSpan(hasDate, hasYear bool) (span interval, longLayout, shortLayout string) {
	longDay := "Mon 2 Jan 2006"
	if !hasYear {
		longDay = "2 Jan"
	}
	switch {
	case iv.unit == millisecond:
		return interval{minute, 1}, "15:04", "15:04"
	case iv.unit <= hour && hasDate:
		return interval{day, 1}, longDay, "2 Jan"
	case iv.unit <= hour || iv.unit == year:
		return interval{}, "", ""
	case iv.unit <= week && hasYear:
		return interval{month, 1}, "Jan 2006", "Jan"
	case iv.unit <= week:
		return interval{month, 1}, "January", "Jan"
	case hasYear:
		return interval{year, 1}, "2006", "2006"
	}
	return interval{}, "", ""
}
