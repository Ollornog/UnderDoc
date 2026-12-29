// SPDX-License-Identifier: MIT

package gridport

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
)

// Number styles of OpenDocument (ODF 1.3, part 3, 16.29), translated from the format codes of SpreadsheetML, so that a
// number with a format stays a number in an .ods file and shows as gridport shows it. A code becomes the data style
// LibreOffice writes for it: a style per section, the sections joined by style:map as LibreOffice joins them. What
// OpenDocument cannot say, or says differently, is not translated, and such a number is written as the text it shows
// (odsUnstyled lists the cases).

// odsStyle is the data style of one number format: its family (number, percentage, date or time) and its XML.
type odsStyle struct {
	family string
	xml    string
}

// odsFamilies are the elements of the families, in the order of odsStyle.family.
var odsFamilies = map[string]string{"number": "number:number-style", "percentage": "number:percentage-style",
	"date": "number:date-style", "time": "number:time-style"}

// odsCountries are the countries of the languages gridport knows, for number:country.
var odsCountries = map[string]string{"en": "US", "de": "DE"}

// odsDataStyle translates a format code into a data style named name, in a language. ok is false when OpenDocument
// cannot hold the code as gridport renders it.
func odsDataStyle(code, name string, l Lang) (odsStyle, bool) {
	raw := splitSections(code)
	sections := make([]section, 0, len(raw))
	for _, r := range raw {
		sections = append(sections, parseSection(r))
	}
	// As pick: a fourth section, or a last one with @, is for texts, which a number never shows.
	if n := len(sections); n == 4 || (n > 1 && sections[n-1].text) {
		sections = sections[:n-1]
	}
	if len(sections) == 0 || len(sections) > 3 {
		return odsStyle{}, false
	}
	for _, s := range sections {
		if s.cond != "" {
			return odsStyle{}, false // conditions are rare, and LibreOffice signs them its own way
		}
		// gridport writes AM and PM as the code does in every language; LibreOffice names them in the language of the
		// style (vorm., nachm.), so such a style is English, which only a fraction of a second would show.
		if hasKind(s.tokens, tAMPM) && l.Code != English.Code {
			if hasKind(s.tokens, tSubSecond) {
				return odsStyle{}, false
			}
			l = English
		}
	}
	// Each section's body. The section for negatives shows the number without its sign, as in pick, unless it would
	// mark it only by colour: then it keeps a minus in front.
	bodies := make([]string, len(sections))
	family := ""
	truncate := true
	for i, s := range sections {
		var sign string
		if i == 1 && s.colour && !hasSign(s) {
			sign = "-"
		}
		f, body, untruncated, ok := odsSection(s, sign)
		if !ok {
			return odsStyle{}, false
		}
		if untruncated {
			truncate = false
		}
		switch {
		case f == "": // an empty section fits any family
		case family == "":
			family = f
		case family != f:
			return odsStyle{}, false
		}
		bodies[i] = body
	}
	if family == "" {
		family = "number"
	}
	// A section for negatives that differs from the first only by its colour is the first: one style, whose minus
	// LibreOffice writes as it writes it for one section (none for what rounds to zero).
	if len(sections) == 2 && sections[1].colour && !hasSign(sections[1]) {
		if _, body, _, _ := odsSection(sections[1], ""); body == bodies[0] {
			sections, bodies = sections[:1], bodies[:1]
		}
	}
	elem := odsFamilies[family]
	head := func(n string) string {
		h := `<` + elem + ` style:name="` + n + `"` + odsLanguage(l)
		if !truncate && family == "time" {
			h += ` number:truncate-on-overflow="false"`
		}
		return h + `>`
	}
	tail := `</` + elem + `>`
	var b strings.Builder
	switch len(sections) {
	case 1:
		b.WriteString(head(name) + bodies[0] + tail)
	case 2:
		// LibreOffice writes "A;B" as the style of B with a map to A for what is not negative.
		b.WriteString(head(name+"P0") + bodies[0] + tail)
		b.WriteString(head(name) + bodies[1] + `<style:map style:condition="value()&gt;=0" style:apply-style-name="` + name + `P0"/>` + tail)
	case 3:
		b.WriteString(head(name+"P0") + bodies[0] + tail)
		b.WriteString(head(name+"P1") + bodies[1] + tail)
		b.WriteString(head(name) + bodies[2] + `<style:map style:condition="value()&gt;0" style:apply-style-name="` + name + `P0"/>` +
			`<style:map style:condition="value()&lt;0" style:apply-style-name="` + name + `P1"/>` + tail)
	}
	return odsStyle{family: family, xml: b.String()}, true
}

func odsLanguage(l Lang) string {
	if l.Code == "" {
		return ""
	}
	out := ` number:language="` + attrEscape(l.Code) + `"`
	if c := odsCountries[l.Code]; c != "" {
		out += ` number:country="` + c + `"`
	}
	return out
}

// odsSection translates one section: its family ("" for a section without anything to show), its body and whether
// its first unit runs over (elapsed time, [h]).
func odsSection(s section, sign string) (string, string, bool, bool) {
	var b strings.Builder
	if sign != "" {
		odsLiteral(&b, sign)
	}
	if len(s.tokens) == 0 {
		return "", b.String(), false, true
	}
	if s.date {
		family, ok, untruncated := odsDateSection(&b, s)
		return family, b.String(), untruncated, ok
	}
	family, ok := odsPlainSection(&b, s)
	return family, b.String(), false, ok
}

func odsLiteral(b *strings.Builder, text string) {
	b.WriteString(`<number:text>`)
	_ = xml.EscapeText(b, []byte(text))
	b.WriteString(`</number:text>`)
}

// odsPlainSection writes a section of digits: a number, a percentage, a scientific number or a fraction, with literals
// before and after it. Literals between the digits (000-000), ? outside a fraction, General and @ are not translated.
func odsPlainSection(b *strings.Builder, s section) (string, bool) {
	first, last := -1, -1
	for i, t := range s.tokens {
		switch t.kind {
		case tZero, tHash, tQuestion, tPoint, tExp, tSlash:
			if first < 0 {
				first = i
			}
			last = i
		case tComma:
			if first >= 0 {
				last = i
			}
		case tAt, tGeneral:
			return "", false
		}
	}
	// A fixed denominator is a literal number right after the slash and belongs to the digits.
	if last >= 0 && s.tokens[last].kind == tSlash && last+1 < len(s.tokens) && s.tokens[last+1].kind == tLit && isNumber(s.tokens[last+1].text) {
		last++
	}
	percents := 0
	for _, t := range s.tokens {
		if t.kind == tPercent {
			percents++
		}
	}
	if percents > 1 {
		return "", false
	}
	family := "number"
	if percents == 1 {
		family = "percentage"
	}
	if first < 0 {
		// Only literals (and perhaps a percent sign): a number that shows nothing of itself.
		for _, t := range s.tokens {
			switch t.kind {
			case tLit:
				odsLiteral(b, t.text)
			case tPercent:
				odsLiteral(b, "%")
			default:
				return "", false
			}
		}
		return family, true
	}
	digits := s.tokens[first : last+1]
	var number string
	var ok bool
	switch {
	case hasKind(digits, tSlash):
		number, ok = odsFraction(digits)
	case hasKind(digits, tExp):
		number, ok = odsScientific(digits)
	default:
		number, ok = odsNumber(digits, s.tokens[last+1:])
	}
	if !ok {
		return "", false
	}
	for i, t := range s.tokens {
		switch {
		case i == first:
			b.WriteString(number)
		case i > first && i <= last:
		case t.kind == tLit:
			odsLiteral(b, t.text)
		case t.kind == tPercent:
			odsLiteral(b, "%")
		case t.kind == tComma:
			// A comma after the digits scales (odsNumber counts it), one before them is a literal.
			if i < first {
				odsLiteral(b, ",")
			}
		default:
			return "", false
		}
	}
	return family, true
}

func hasKind(ts []token, k tokenKind) bool {
	for _, t := range ts {
		if t.kind == k {
			return true
		}
	}
	return false
}

// odsNumber writes number:number for a run of digits like #,##0.00; after is what follows the run, whose commas divide
// by a thousand each.
func odsNumber(digits, after []token) (string, bool) {
	var intPH, fracPH []token
	afterPoint, thousands := false, false
	scale := 0
	for i, t := range digits {
		switch t.kind {
		case tZero, tHash:
			if afterPoint {
				fracPH = append(fracPH, t)
			} else {
				intPH = append(intPH, t)
			}
		case tPoint:
			if afterPoint {
				return "", false
			}
			afterPoint = true
		case tComma:
			switch {
			case !afterPoint && nextDigit(digits, i) && len(intPH) > 0:
				thousands = true
			case !nextDigit(digits, i):
				scale++
			default:
				return "", false
			}
		default:
			return "", false // ? and literals between the digits
		}
	}
	for _, t := range after {
		if t.kind == tComma {
			scale++
		}
	}
	minInt, ok := leadingHashes(intPH)
	if !ok {
		return "", false
	}
	minDec, ok := trailingZeros(fracPH)
	if !ok {
		return "", false
	}
	out := `<number:number number:decimal-places="` + strconv.Itoa(len(fracPH)) + `" number:min-decimal-places="` + strconv.Itoa(minDec) +
		`" number:min-integer-digits="` + strconv.Itoa(minInt) + `"`
	if thousands {
		out += ` number:grouping="true"`
	}
	if scale > 0 {
		out += ` number:display-factor="` + strconv.FormatFloat(math.Pow(1000, float64(scale)), 'f', -1, 64) + `"`
	}
	return out + `/>`, true
}

// leadingHashes counts the zeros of whole-number placeholders written as #…#0…0, the only order OpenDocument holds.
func leadingHashes(ph []token) (int, bool) {
	zeros := 0
	for _, t := range ph {
		switch {
		case t.kind == tZero:
			zeros++
		case zeros > 0:
			return 0, false
		}
	}
	return zeros, true
}

// trailingZeros counts the zeros of decimal placeholders written as 0…0#…#.
func trailingZeros(ph []token) (int, bool) {
	zeros, hashes := 0, 0
	for _, t := range ph {
		switch {
		case t.kind == tZero && hashes > 0:
			return 0, false
		case t.kind == tZero:
			zeros++
		default:
			hashes++
		}
	}
	return zeros, true
}

// odsScientific writes number:scientific-number for 0.00E+00 and the engineering form ##0.0E+0.
func odsScientific(digits []token) (string, bool) {
	var intPH, fracPH, expPH []token
	afterPoint, afterExp, plus := false, false, false
	for _, t := range digits {
		switch t.kind {
		case tZero, tHash:
			switch {
			case afterExp:
				expPH = append(expPH, t)
			case afterPoint:
				fracPH = append(fracPH, t)
			default:
				intPH = append(intPH, t)
			}
		case tPoint:
			if afterPoint || afterExp {
				return "", false
			}
			afterPoint = true
		case tExp:
			afterExp, plus = true, t.text == "+"
		default:
			return "", false
		}
	}
	minInt, ok := leadingHashes(intPH)
	if !ok || len(expPH) == 0 || countKind(expPH, tZero) != len(expPH) {
		return "", false
	}
	minDec, ok := trailingZeros(fracPH)
	if !ok {
		return "", false
	}
	interval := 1
	if len(intPH) > 1 && intPH[0].kind == tHash {
		interval = len(intPH)
	}
	return `<number:scientific-number number:decimal-places="` + strconv.Itoa(len(fracPH)) + `" number:min-decimal-places="` +
		strconv.Itoa(minDec) + `" number:min-integer-digits="` + strconv.Itoa(minInt) + `" number:min-exponent-digits="` +
		strconv.Itoa(len(expPH)) + `" number:exponent-interval="` + strconv.Itoa(interval) + `" number:forced-exponent-sign="` +
		strconv.FormatBool(plus) + `"/>`, true
}

// odsFraction writes number:fraction for # ?/?, # ??/??, # ?/8 and the like: a whole part, a space, the numerator and
// the denominator. A fraction without a whole part is not translated.
func odsFraction(digits []token) (string, bool) {
	var whole, num, den []token
	fixedDen := ""
	stage := 0 // 0 whole, 1 the space, 2 numerator, 3 denominator
	for _, t := range digits {
		switch {
		case t.kind == tHash || t.kind == tZero || t.kind == tQuestion:
			switch stage {
			case 0:
				whole = append(whole, t)
			case 1, 2:
				stage = 2
				num = append(num, t)
			case 3:
				if fixedDen != "" {
					return "", false
				}
				den = append(den, t)
			}
		case t.kind == tLit && stage == 0 && strings.TrimSpace(t.text) == "" && len(whole) > 0:
			stage = 1
		case t.kind == tSlash && stage == 2:
			stage = 3
		case t.kind == tLit && stage == 3 && isNumber(t.text) && len(den) == 0:
			fixedDen = strings.TrimSpace(t.text)
		default:
			return "", false
		}
	}
	if stage != 3 || len(whole) == 0 || len(num) == 0 || (len(den) == 0 && fixedDen == "") {
		return "", false
	}
	minInt, ok := leadingHashes(whole)
	if !ok || countKind(whole, tQuestion) > 0 {
		return "", false
	}
	out := `<number:fraction number:min-integer-digits="` + strconv.Itoa(minInt) + `" number:min-numerator-digits="` +
		strconv.Itoa(len(num)) + `" loext:max-numerator-digits="` + strconv.Itoa(len(num)) + `"`
	if fixedDen != "" {
		d, err := strconv.Atoi(fixedDen)
		if err != nil || d <= 0 {
			return "", false
		}
		out += ` number:min-denominator-digits="` + strconv.Itoa(len(fixedDen)) + `" number:denominator-value="` + strconv.Itoa(d) + `"`
	} else {
		if len(den) > 9 {
			return "", false
		}
		out += ` number:min-denominator-digits="` + strconv.Itoa(len(den)) + `" number:max-denominator-value="` +
			strconv.Itoa(int(math.Pow(10, float64(len(den))))-1) + `"`
	}
	return out + `/>`, true
}

// odsDateSection writes a section of a date or a time. Its family is date when it shows a year, a month or a day, time
// otherwise; elapsed time ([h], [mm], [ss]) only stands first, and only in a time. mmmmm (the first letter of a month)
// and a/p have no element in OpenDocument.
func odsDateSection(b *strings.Builder, s section) (string, bool, bool) {
	family := "time"
	for _, t := range s.tokens {
		if t.kind == tYear || t.kind == tMonth || t.kind == tDay {
			family = "date"
		}
	}
	long := func(n int) string {
		if n >= 2 {
			return ` number:style="long"`
		}
		return ""
	}
	untruncated := false
	timeSeen := false
	var seconds *strings.Builder // the open number:seconds, closed when its fraction is known
	closeSeconds := func(decimals int) {
		if seconds == nil {
			return
		}
		b.WriteString(seconds.String())
		if decimals > 0 {
			b.WriteString(` number:decimal-places="` + strconv.Itoa(decimals) + `"`)
		}
		b.WriteString(`/>`)
		seconds = nil
	}
	for _, t := range s.tokens {
		if t.kind != tSubSecond {
			closeSeconds(0)
		}
		switch t.kind {
		case tLit:
			odsLiteral(b, t.text)
		case tPoint:
			odsLiteral(b, ".")
		case tZero:
			odsLiteral(b, "0")
		case tPercent:
			odsLiteral(b, "%")
		case tSlash:
			odsLiteral(b, "/")
		case tComma:
			odsLiteral(b, ",")
		case tYear:
			if t.n <= 2 {
				b.WriteString(`<number:year/>`)
			} else {
				b.WriteString(`<number:year number:style="long"/>`)
			}
		case tMonth:
			switch {
			case t.n <= 2:
				b.WriteString(`<number:month` + long(t.n) + `/>`)
			case t.n == 3:
				b.WriteString(`<number:month number:textual="true"/>`)
			case t.n == 5:
				return "", false, false
			default:
				b.WriteString(`<number:month number:style="long" number:textual="true"/>`)
			}
		case tDay:
			switch {
			case t.n <= 2:
				b.WriteString(`<number:day` + long(t.n) + `/>`)
			case t.n == 3:
				b.WriteString(`<number:day-of-week/>`)
			default:
				b.WriteString(`<number:day-of-week number:style="long"/>`)
			}
		case tHour:
			timeSeen = true
			b.WriteString(`<number:hours` + long(t.n) + `/>`)
		case tMinute:
			timeSeen = true
			b.WriteString(`<number:minutes` + long(t.n) + `/>`)
		case tSecond:
			timeSeen = true
			seconds = &strings.Builder{}
			seconds.WriteString(`<number:seconds` + long(t.n))
		case tSubSecond:
			if seconds == nil {
				return "", false, false
			}
			closeSeconds(t.n)
		case tAMPM:
			if t.text != "AM/PM" {
				return "", false, false
			}
			b.WriteString(`<number:am-pm/>`)
		case tElapsedH, tElapsedM, tElapsedS:
			if timeSeen || family != "time" {
				return "", false, false
			}
			timeSeen, untruncated = true, true
			switch t.kind {
			case tElapsedH:
				b.WriteString(`<number:hours` + long(t.n) + `/>`)
			case tElapsedM:
				b.WriteString(`<number:minutes` + long(t.n) + `/>`)
			default:
				seconds = &strings.Builder{}
				seconds.WriteString(`<number:seconds` + long(t.n))
			}
		default:
			return "", false, false
		}
	}
	closeSeconds(0)
	return family, true, untruncated
}

// odsDateValue is the office:date-value of a serial number, as serialDate counts it; ok is false for what has no date
// (before 1 March 1900 in the system of 1900, which counts a 29 February 1900, and what Excel shows as hashes).
func odsDateValue(v float64, date1904 bool) (string, bool) {
	days, ms, ok := odsSplit(v)
	if !ok || (!date1904 && days <= 60) {
		return "", false
	}
	year, month, day, _ := serialDate(days, date1904)
	return pad(strconv.Itoa(year), 4) + "-" + pad(strconv.Itoa(int(month)), 2) + "-" + pad(strconv.Itoa(day), 2) + "T" + odsClock(ms, false), true
}

// odsTimeValue is the office:time-value of a serial number: a duration of hours, minutes and seconds.
func odsTimeValue(v float64) (string, bool) {
	days, ms, ok := odsSplit(v)
	if !ok {
		return "", false
	}
	return "PT" + odsClock(int64(days)*86400000+ms, true), true
}

// odsSplit splits a serial number into whole days and the milliseconds of the day; ok is false outside what Excel
// shows (negative, or after 31 December 9999).
func odsSplit(v float64) (int, int64, bool) {
	if math.IsNaN(v) || v < 0 || v > 2958465.99999999 {
		return 0, 0, false
	}
	total := int64(math.Round(v * 86400000))
	return int(total / 86400000), total % 86400000, true
}

// odsClock writes milliseconds as HH:MM:SS(.mmm), or for a duration as HHHMMMSS(.mmm)S.
func odsClock(ms int64, duration bool) string {
	h, m, s, f := ms/3600000, ms/60000%60, ms/1000%60, ms%1000
	sec := pad(strconv.FormatInt(s, 10), 2)
	if f > 0 {
		sec += "." + pad(strconv.FormatInt(f, 10), 3)
	}
	if duration {
		return pad(strconv.FormatInt(h, 10), 2) + "H" + pad(strconv.FormatInt(m, 10), 2) + "M" + sec + "S"
	}
	return pad(strconv.FormatInt(h, 10), 2) + ":" + pad(strconv.FormatInt(m, 10), 2) + ":" + sec
}
