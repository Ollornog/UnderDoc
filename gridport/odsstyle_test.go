// SPDX-License-Identifier: MIT

package gridport

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

// TestODSStylesAsLibreOfficeWritesThem: the codes of the fixture become the data styles LibreOffice itself wrote for them
// in budget.ods (apart from the name, the language and the colour, which gridport leaves out).
func TestODSStylesAsLibreOfficeWritesThem(t *testing.T) {
	for code, want := range map[string]string{
		"#,##0.00 [$€-407]": `<number:number number:decimal-places="2" number:min-decimal-places="2" number:min-integer-digits="1" number:grouping="true"/><number:text> €</number:text>`,
		"0.0%":              `<number:percentage-style style:name="N1" number:language="en" number:country="US"><number:number number:decimal-places="1" number:min-decimal-places="1" number:min-integer-digits="1"/><number:text>%</number:text></number:percentage-style>`,
		"0.00E+00":          `<number:scientific-number number:decimal-places="2" number:min-decimal-places="2" number:min-integer-digits="1" number:min-exponent-digits="2" number:exponent-interval="1" number:forced-exponent-sign="true"/>`,
		"# ?/?":             `<number:fraction number:min-integer-digits="0" number:min-numerator-digits="1" loext:max-numerator-digits="1" number:min-denominator-digits="1" number:max-denominator-value="9"/>`,
		`#,##0.0,,"M"`:      `<number:number number:decimal-places="1" number:min-decimal-places="1" number:min-integer-digits="1" number:grouping="true" number:display-factor="1000000"/><number:text>M</number:text>`,
		"DD.MM.YYYY":        `<number:date-style style:name="N1" number:language="en" number:country="US"><number:day number:style="long"/><number:text>.</number:text><number:month number:style="long"/><number:text>.</number:text><number:year number:style="long"/></number:date-style>`,
		"YYYY-MM-DD HH:MM":  `<number:year number:style="long"/><number:text>-</number:text><number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/><number:text> </number:text><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/>`,
		"[HH]:MM":           `<number:time-style style:name="N1" number:language="en" number:country="US" number:truncate-on-overflow="false"><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/></number:time-style>`,
		"#,##0.00;[RED]-#,##0.00": `<number:number-style style:name="N1" number:language="en" number:country="US"><number:text>-</number:text><number:number number:decimal-places="2" number:min-decimal-places="2" number:min-integer-digits="1" number:grouping="true"/>` +
			`<style:map style:condition="value()&gt;=0" style:apply-style-name="N1P0"/></number:number-style>`,
	} {
		st, ok := odsDataStyle(code, "N1", English)
		if !ok {
			t.Errorf("%s: no style", code)
			continue
		}
		if !strings.Contains(st.xml, want) {
			t.Errorf("%s:\n%s\nwant within it\n%s", code, st.xml, want)
		}
	}
	if st, _ := odsDataStyle("0.00", "N1", German); !strings.Contains(st.xml, `number:language="de" number:country="DE"`) {
		t.Errorf("German: %s", st.xml)
	}
	// LibreOffice names AM and PM in the language of the style, gridport as the code writes them: such a style is
	// English in every language.
	if st, _ := odsDataStyle("h:mm AM/PM", "N1", German); !strings.Contains(st.xml, `number:language="en" number:country="US"`) {
		t.Errorf("AM/PM in German: %s", st.xml)
	}
	if _, ok := odsDataStyle("h:mm:ss.0 AM/PM", "N1", German); ok {
		t.Error("AM/PM with a fraction of a second in German has a style, whose decimal sign would be English")
	}
	// A section for negatives that differs only by its colour is one style, whose minus LibreOffice drops where the
	// number rounds to zero; one with another body keeps its minus as a literal.
	if st, _ := odsDataStyle("0.00;[Red]0.00", "N1", English); strings.Contains(st.xml, "style:map") || strings.Contains(st.xml, "<number:text>-") {
		t.Errorf("a negative only in colour: %s", st.xml)
	}
	if st, _ := odsDataStyle(`0.00;[Red]0.0" neg"`, "N1", English); !strings.Contains(st.xml, `<number:text>-</number:text><number:number number:decimal-places="1"`) {
		t.Errorf("a negative in colour of its own form: %s", st.xml)
	}
}

// TestODSMimetypeFirstAndPlain: the package starts with the mimetype, stored, its sizes in the local header, without a
// data descriptor or an extra field, so its text stands at byte 38 (ODF 1.3, part 2, 3.3); LibreOffice refuses the
// file otherwise.
func TestODSMimetypeFirstAndPlain(t *testing.T) {
	wb, _ := FromRows("S", [][]string{{"a", "1"}})
	var b bytes.Buffer
	if err := WriteODS(&b, wb, English); err != nil {
		t.Fatal(err)
	}
	h := b.Bytes()
	le := func(i int) int { return int(h[i]) | int(h[i+1])<<8 }
	if string(h[:4]) != "PK\x03\x04" || le(6)&8 != 0 || le(8) != 0 || le(26) != 8 || le(28) != 0 || string(h[30:38]) != "mimetype" ||
		string(h[38:38+len(TypeODS)]) != TypeODS {
		t.Errorf("the local header of the mimetype: flags %#x, method %d, name %d, extra %d, %q", le(6), le(8), le(26), le(28), h[30:38+len(TypeODS)])
	}
}

// TestODSUnstyledCodes: what OpenDocument cannot hold as gridport shows it gets no style, and such a number is written
// as its text; everything else of the acceptance gets one.
func TestODSUnstyledCodes(t *testing.T) {
	for _, f := range acceptFormats {
		code := f.code
		if strings.HasPrefix(code, builtInMark) {
			code = (&Workbook{Formats: []string{"General", code}}).Format(1, English)
		}
		if _, ok := odsDataStyle(code, "N1", English); ok == f.text {
			t.Errorf("%q: styled %v, want %v", f.code, ok, !f.text)
		}
	}
}

// TestODSCellValues: a percentage, a date, a time and a plain number are written with the type and the value
// OpenDocument has for them; a date before 1 March 1900, a negative time and a number with a code OpenDocument cannot
// hold are written as their text.
func TestODSCellValues(t *testing.T) {
	wb := &Workbook{Formats: []string{"General", "0.0%", "yyyy-mm-dd hh:mm:ss.000", "[h]:mm", "0.00", "0.0?", "hh:mm"}}
	wb.Sheets = []Sheet{{Name: "S", Rows: []Row{{N: 1, Cells: []Cell{
		{Col: 1, Kind: Number, Value: "0.256", Format: 1}, {Col: 2, Kind: Number, Value: "45031.75", Format: 2},
		{Col: 3, Kind: Number, Value: "1.5", Format: 3}, {Col: 4, Kind: Number, Value: "-89.9", Format: 4},
		{Col: 5, Kind: Number, Value: "60", Format: 2}, {Col: 6, Kind: Number, Value: "-1", Format: 3},
		{Col: 7, Kind: Number, Value: "1.25", Format: 5}, {Col: 8, Kind: Number, Value: "12.5"},
		{Col: 9, Kind: Number, Value: "45031.0000115741", Format: 2}, {Col: 10, Kind: Number, Value: "0.999999999", Format: 6},
	}}}}}
	var b bytes.Buffer
	if err := WriteODS(&b, wb, English); err != nil {
		t.Fatal(err)
	}
	content := string(unzipAll(t, b.Bytes()))
	for _, want := range []string{
		`<table:table-cell table:style-name="ce1" office:value-type="percentage" office:value="0.256"><text:p>25.6%</text:p>`,
		`<table:table-cell table:style-name="ce2" office:value-type="date" office:date-value="2023-04-15T18:00:00"><text:p>2023-04-15 18:00:00.000</text:p>`,
		`<table:table-cell table:style-name="ce3" office:value-type="time" office:time-value="PT36H00M00S"><text:p>36:00</text:p>`,
		`<table:table-cell table:style-name="ce4" office:value-type="float" office:value="-89.9"><text:p>-89.90</text:p>`,
		`<table:table-cell office:value-type="string"><text:p>1900-02-29 00:00:00.000</text:p>`,
		`<table:table-cell office:value-type="string"><text:p>#######</text:p>`,
		`<table:table-cell office:value-type="string"><text:p>1.25</text:p>`,
		`<table:table-cell office:value-type="float" office:value="12.5"><text:p>12.5</text:p>`,
		`office:date-value="2023-04-15T00:00:01"><text:p>2023-04-15 00:00:01.000</text:p>`,
		`office:time-value="PT24H00M00S"><text:p>00:00</text:p>`,
	} {
		if !strings.Contains(content, want) {
			t.Errorf("the ODS lacks %s", want)
		}
	}
	wb.Sheets[0].Rows = append(wb.Sheets[0].Rows, Row{N: 2, Cells: []Cell{{Col: 1, Kind: Bool, Value: "1"}}})
	b.Reset()
	if err := WriteODS(&b, wb, German); err != nil {
		t.Fatal(err)
	}
	content = string(unzipAll(t, b.Bytes()))
	// Without a boolean style LibreOffice shows a boolean as 1.
	for _, want := range []string{`<number:boolean-style style:name="NB" number:language="de" number:country="DE"><number:boolean/></number:boolean-style>`,
		`<table:table-cell table:style-name="ceB" office:value-type="boolean" office:boolean-value="true"><text:p>WAHR</text:p>`} {
		if !strings.Contains(content, want) {
			t.Errorf("the ODS lacks %s", want)
		}
	}
	if strings.Contains(content, `N5"`) || strings.Contains(content, `"ce5"`) {
		t.Error("a code OpenDocument cannot hold has a style")
	}
	wellFormed(t, content)
}

// TestODSStyleLiteralsAreEscaped: the literals of a code come from the file that was read; markup in them stays text
// of number:text and the content stays well-formed.
func TestODSStyleLiteralsAreEscaped(t *testing.T) {
	wb := &Workbook{Formats: []string{"General", `"</number:text><x a='1'>&amp;"0.00"]]>"`, `[$<b>&-407]0`, `dd"<?pi?>"mm`}}
	wb.Sheets = []Sheet{{Name: "S", Rows: []Row{{N: 1, Cells: []Cell{
		{Col: 1, Kind: Number, Value: "1", Format: 1}, {Col: 2, Kind: Number, Value: "2", Format: 2}, {Col: 3, Kind: Number, Value: "45000", Format: 3}}}}}}
	var b bytes.Buffer
	if err := WriteODS(&b, wb, German); err != nil {
		t.Fatal(err)
	}
	content := string(unzipAll(t, b.Bytes()))
	for _, want := range []string{`<number:text>&lt;/number:text&gt;&lt;x a=&#39;1&#39;&gt;&amp;amp;</number:text>`, `<number:text>&lt;b&gt;&amp;</number:text>`, `<number:text>&lt;?pi?&gt;</number:text>`} {
		if !strings.Contains(content, want) {
			t.Errorf("the ODS lacks %s", want)
		}
	}
	if strings.Count(content, "<x ") > 0 || strings.Contains(content, "<b>") || strings.Contains(content, "<?pi") {
		t.Error("markup of a code came through")
	}
	wellFormed(t, content)
}

func wellFormed(t *testing.T, content string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(content))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("the content is not well-formed: %v", err)
		}
	}
}
