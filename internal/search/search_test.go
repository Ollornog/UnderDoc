// SPDX-License-Identifier: MIT

package search

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSectionsFollowHeadings(t *testing.T) {
	blocks := []Block{
		{"b1", "Intro text."},
		{"b2", "## Kartenzahlung"},
		{"b3", "Karte vorhalten.\n\n| Code | Bedeutung |\n|---|---|\n| E-1042 | Terminal |"},
		{"b4", "### PIN"},
		{"b5", "Vier Ziffern."},
		{"b6", "# Ende"},
	}
	sections := Sections(BlockParts(blocks))
	want := []Section{
		{Anchor: "b1", Text: "Intro text."},
		{Anchor: "b2", Heading: "Kartenzahlung", Level: 2, Text: "Karte vorhalten. Code Bedeutung E-1042 Terminal"},
		{Anchor: "b4", Heading: "PIN", Level: 3, Text: "Vier Ziffern."},
		{Anchor: "b6", Heading: "Ende", Level: 1},
	}
	if !slices.Equal(sections, want) {
		t.Errorf("one section per heading, tables as text:\n%+v\nwant\n%+v", sections, want)
	}
}

// TestFileSectionsByPage: the text of a PDF gives each page its own sections, opening at that page and headed with its
// number; an attachment keeps the block that shows it. Text without pages stays one run (ADR-34).
func TestFileSectionsByPage(t *testing.T) {
	got := FileSections("Alpha one.\fBeta two.\n\nGamma.\f\fDelta.", "", "")
	want := []Section{{Anchor: "page=1", Heading: "Page 1", Text: "Alpha one."}, {Anchor: "page=2", Heading: "Page 2", Text: "Beta two. Gamma."},
		{Anchor: "page=4", Heading: "Page 4", Text: "Delta."}}
	if !slices.Equal(got, want) {
		t.Errorf("the sections of a file by page:\n%+v\nwant %+v", got, want)
	}
	if got := FileSections("One.\fTwo.", "b3", "scan.pdf"); len(got) != 2 || got[1].Anchor != "b3" || got[1].Heading != "scan.pdf · page 2" {
		t.Errorf("an attachment keeps its block: %+v", got)
	}
	if got := FileSections("Only text.", "", "notes.txt"); len(got) != 1 || got[0].Anchor != "" || got[0].Heading != "notes.txt" {
		t.Errorf("a text without pages: %+v", got)
	}
}

func TestSectionsOfAWholePage(t *testing.T) {
	page := []byte("# Kasse\n\nIntro.\n\n## Storno\n\nBon verwerfen.\n")
	sections := Sections(PageParts(page, "Kasse"))
	if len(sections) != 2 || sections[0].Anchor != "" || sections[1].Anchor != "h-storno" || sections[1].Heading != "Storno" {
		t.Errorf("the first heading repeating the title is left out, headings keep their anchors: %+v", sections)
	}
}

func TestLongSectionsAreSplit(t *testing.T) {
	word := strings.Repeat("wort ", 1000)
	sections := Sections(BlockParts([]Block{{"b1", "## Lang"}, {"b2", word}, {"b3", word}}))
	if len(sections) != 2 || sections[1].Heading != "Lang" || sections[1].Anchor != "b3" {
		t.Errorf("a long section goes on with its heading at the next block: %d %+v", len(sections), sections)
	}
}

func TestPasswordsNeverReachTheText(t *testing.T) {
	for _, body := range []string{`Zugang: ::secret{id="k7x9"} bitte nicht weitergeben`, `::secret{id="k7x9"}`,
		`::embed{ref="abc123"}`, `::secret[Router]{id="k7x9"}`} {
		for _, s := range Sections(BlockParts([]Block{{"b1", body}})) {
			if strings.Contains(s.Text, "k7x9") || strings.Contains(s.Text, "secret") || strings.Contains(s.Text, "abc123") {
				t.Errorf("%q left %q in the text (ADR-7)", body, s.Text)
			}
		}
	}
}

func TestPrepareFillsCodes(t *testing.T) {
	d := Doc{Title: "E-1042: Terminal", Heading: "Siehe HTTP 503", Body: "Auch ORA-00942 und markiert."}
	d.Prepare()
	if !slices.Equal(d.TitleCodes, []string{"e1042"}) || !slices.Equal(d.HeadingCodes, []string{"http503"}) {
		t.Errorf("codes by place: %v %v", d.TitleCodes, d.HeadingCodes)
	}
	if !slices.Equal(d.Codes, []string{"e1042", "http503", "ora00942"}) || !slices.Contains(d.CodeParts, "942") {
		t.Errorf("all codes and their parts: %v %v", d.Codes, d.CodeParts)
	}
	if strings.ContainsAny(d.Body, MarkStart+MarkEnd) || d.Tags == nil || d.Readers == nil {
		t.Errorf("no marker characters, no nil lists: %q %v %v", d.Body, d.Tags, d.Readers)
	}
}

func TestFragments(t *testing.T) {
	got := Fragments("a b cd")
	want := []Fragment{{Text: "a "}, {Text: "b", Match: true}, {Text: " c"}, {Text: "d", Match: true}}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestSnippetMarksCodesAndWords(t *testing.T) {
	text := strings.Repeat("Vorher. ", 20) + "Der Netzwerkdrucker meldet E-1042 und Drucker zwei auch."
	fragments := Snippet(text, []string{"e1042"}, []string{"drucker"})
	var marked []string
	for _, f := range fragments {
		if f.Match {
			marked = append(marked, f.Text)
		}
	}
	if !slices.Equal(marked, []string{"E-1042", "Drucker"}) || fragments[0].Text != "… " {
		t.Errorf("codes as a whole, words at their start, cut around the first: %+v", fragments)
	}
}

// fake is an engine in memory: records, and what it was asked.
type fake struct {
	docs    map[string]Doc
	fail    error
	queries []Query
	// mark is the mark of the index, kept apart from the records so that tests count only those; marks counts SetMark.
	mark  string
	marks int
}

func (f *fake) Name() string                                  { return "fake" }
func (f *fake) Prepare(context.Context, string) (bool, error) { return len(f.docs) == 0, f.fail }
func (f *fake) Drop(context.Context, string) error            { f.docs, f.mark = nil, ""; return nil }
func (f *fake) SetMark(_ context.Context, _, mark string) error {
	if f.fail != nil {
		return f.fail
	}
	f.mark = mark
	f.marks++
	return nil
}
func (f *fake) Mark(context.Context, string) (string, error) { return f.mark, f.fail }
func (f *fake) Replace(_ context.Context, _ string, keys []Key, docs []Doc) error {
	if f.fail != nil {
		return f.fail
	}
	if f.docs == nil {
		f.docs = map[string]Doc{}
	}
	for id, d := range f.docs {
		if slices.Contains(keys, Key{d.Source, d.Key}) {
			delete(f.docs, id)
		}
	}
	for _, d := range docs {
		f.docs[d.ID] = d
	}
	return nil
}

// Search knows only what the service asks for codes: the records with one of the codes in a field.
func (f *fake) Search(_ context.Context, _ string, q Query) (Answer, error) {
	f.queries = append(f.queries, q)
	if f.fail != nil {
		return Answer{}, f.fail
	}
	var answer Answer
	for _, d := range f.docs {
		match := q.Text != "" && strings.Contains(strings.ToLower(d.Title+" "+d.Body), strings.ToLower(q.Text))
		for _, c := range q.Codes {
			field := map[string][]string{FieldTitleCodes: d.TitleCodes, FieldHeadingCodes: d.HeadingCodes, FieldCodes: d.Codes, FieldCodeParts: d.CodeParts}[c.Field]
			if slices.ContainsFunc(c.Codes, func(code string) bool { return slices.Contains(field, code) }) {
				match = true
			}
		}
		if match {
			answer.Found = append(answer.Found, Found{Doc: d})
		}
	}
	slices.SortFunc(answer.Found, func(a, b Found) int { return strings.Compare(a.Doc.ID, b.Doc.ID) })
	return answer, nil
}

type fakeFallback struct{ asked string }

func (f *fakeFallback) Titles(_ context.Context, text, _ string, _, _ []string, _ int) ([]Hit, error) {
	f.asked = text
	return []Hit{{Object: "t", Title: text, Type: "page"}}, nil
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func load(engine Engine, objects map[string][2]string) {
	for object, tb := range objects {
		key := Key{"object", object}
		d := Doc{Object: object, Title: tb[0], Body: tb[1], Readers: []string{Everyone}, Source: "object", Key: object, ID: DocID(key, 0)}
		d.Prepare()
		_ = engine.Replace(context.Background(), "t", []Key{key}, []Doc{d})
	}
}

func TestCodesComeInTiers(t *testing.T) {
	engine := &fake{}
	load(engine, map[string][2]string{
		"mention": {"Runbook Kasse", "Bei E-1042 neu starten."},
		"catalog": {"E-1042: Terminal antwortet nicht", "Netzwerk prüfen."},
		"other":   {"KB5005565: Drucker meldet E-1042", "Treiber."},
		"part":    {"Liste", "Terminal 1042 im Lager."},
	})
	service := NewService(engine, nil, "t", quiet())
	result, err := service.Search(context.Background(), Request{Text: "E-1042", Account: "a"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range result.Hits {
		got = append(got, h.Object)
	}
	want := []string{"catalog", "other", "mention", "part"}
	if !slices.Equal(got, want) {
		t.Errorf("title leading, title, text, then by a part: %v, want %v", got, want)
	}
	for _, q := range engine.queries {
		if !slices.Equal(q.Readers, Readers("a")) {
			t.Errorf("every query carries the readers: %+v", q)
		}
		if q.Text != "" {
			t.Errorf("a query of codes alone never searches them as text, where typing errors would match: %+v", q)
		}
	}
}

func TestFallbackWithoutEngine(t *testing.T) {
	fallback := &fakeFallback{}
	result, err := NewService(nil, fallback, "t", quiet()).Search(context.Background(), Request{Text: " Kasse ", Account: "a"})
	if err != nil || result.Engine != EngineTitles || result.Notice != NoticeNoService || fallback.asked != "Kasse" || len(result.Hits) != 1 {
		t.Errorf("without an engine the titles answer, and say so: %+v %v", result, err)
	}
	fallback = &fakeFallback{}
	result, err = NewService(&fake{fail: errors.New("down")}, fallback, "t", quiet()).Search(context.Background(), Request{Text: "Kasse", Account: "a"})
	if err != nil || result.Notice != NoticeServiceDown || len(result.Hits) != 1 {
		t.Errorf("an engine that fails hands over to the titles: %+v %v", result, err)
	}
	// Kinds left out, those of modules that are off (ADR-38), are left out of the titles as well.
	for types, want := range map[string]int{"page": 0, "card": 1} {
		result, err = NewService(nil, &fakeFallback{}, "t", quiet()).Search(context.Background(), Request{Text: "Kasse", Account: "a", Filters: Filters{NotTypes: []string{types}}})
		if err != nil || len(result.Hits) != want {
			t.Errorf("titles without the kind %s: %+v %v", types, result.Hits, err)
		}
	}
	// A limit to objects holds for the titles as well (ADR-33, the filter "AI changes to check").
	for objects, want := range map[string]int{"t": 1, "u": 0} {
		result, err = NewService(nil, &fakeFallback{}, "t", quiet()).Search(context.Background(), Request{Text: "Kasse", Account: "a", Filters: Filters{Objects: []string{objects}}})
		if err != nil || len(result.Hits) != want {
			t.Errorf("titles limited to %s: %+v %v", objects, result.Hits, err)
		}
	}
}

// memoryQueue is a queue in memory.
type memoryQueue struct {
	keys     []Key
	retried  []Key
	versions map[string]string
}

func (q *memoryQueue) Claim(_ context.Context, n int) ([]Key, error) {
	n = min(n, len(q.keys))
	out := q.keys[:n]
	q.keys = q.keys[n:]
	return out, nil
}
func (q *memoryQueue) Retry(_ context.Context, keys []Key, _ time.Duration) error {
	q.retried = append(q.retried, keys...)
	return nil
}
func (q *memoryQueue) Enqueue(_ context.Context, keys []Key) error {
	q.keys = append(q.keys, keys...)
	return nil
}
func (q *memoryQueue) Version(_ context.Context, index string) (string, error) {
	return q.versions[index], nil
}
func (q *memoryQueue) SetVersion(_ context.Context, index, version string) error {
	if q.versions == nil {
		q.versions = map[string]string{}
	}
	q.versions[index] = version
	return nil
}

type mapSource map[string]string

func (m mapSource) Name() string { return "object" }
func (m mapSource) Keys(context.Context) ([]string, error) {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys, nil
}
func (m mapSource) Docs(_ context.Context, key string) ([]Doc, error) {
	body, ok := m[key]
	if !ok {
		return nil, nil
	}
	if body == "broken" {
		return nil, errors.New("cannot read")
	}
	return []Doc{{Object: key, Title: key, Body: body, Readers: []string{Everyone}}}, nil
}

func TestIndexerBuildsAndKeepsUp(t *testing.T) {
	ctx := context.Background()
	engine, queue := &fake{}, &memoryQueue{}
	source := mapSource{"a": "Erste Seite", "b": "Zweite Seite mit E-1042"}
	ix := NewIndexer(engine, queue, "t", quiet(), source)
	if err := ix.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if len(queue.keys) != 2 || queue.versions["fake/t"] != "1" {
		t.Fatalf("a new index queues every key and records the version: %+v", queue)
	}
	if err := ix.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if len(engine.docs) != 2 {
		t.Fatalf("both pages are in the index: %v", engine.docs)
	}
	for _, d := range engine.docs {
		if d.Source != "object" || d.ID == "" || (d.Key == "b" && !slices.Contains(d.Codes, "e1042")) {
			t.Errorf("the indexer sets source, key, ID and codes: %+v", d)
		}
	}
	if err := ix.Prepare(ctx); err != nil || len(queue.keys) != 0 {
		t.Errorf("an index that is up to date is not built again: %v %v", queue.keys, err)
	}
	delete(source, "a")
	source["c"] = "broken"
	_ = queue.Enqueue(ctx, []Key{{"object", "a"}, {"object", "c"}, {"gone-source", "x"}})
	if err := ix.Drain(ctx); err == nil {
		t.Error("a key the source cannot read is an error")
	}
	if _, kept := engine.docs[DocID(Key{"object", "a"}, 0)]; kept {
		t.Error("a key without records leaves the index")
	}
	if !slices.Equal(queue.retried, []Key{{"object", "c"}}) {
		t.Errorf("only the failed key waits for another try: %v", queue.retried)
	}
	engine.fail = errors.New("down")
	_ = queue.Enqueue(ctx, []Key{{"object", "b"}})
	queue.retried = nil
	if err := ix.Drain(ctx); err == nil || !slices.Equal(queue.retried, []Key{{"object", "b"}}) {
		t.Errorf("when the engine fails, the keys go back into the queue: %v %v", queue.retried, err)
	}
}

// versionedSource is a source whose records carry a version.
type versionedSource struct {
	mapSource
	version string
}

func (v *versionedSource) Version() string { return v.version }

func TestANewSourceVersionBuildsAgain(t *testing.T) {
	ctx := context.Background()
	engine, queue := &fake{}, &memoryQueue{}
	source := &versionedSource{mapSource{"a": "Erste Seite"}, "1"}
	ix := NewIndexer(engine, queue, "t", quiet(), source)
	if err := ix.Prepare(ctx); err != nil || ix.Drain(ctx) != nil {
		t.Fatal(err)
	}
	if queue.versions["fake/t"] != "1+object-1" {
		t.Errorf("the version names the source's: %q", queue.versions["fake/t"])
	}
	if err := ix.Prepare(ctx); err != nil || len(queue.keys) != 0 {
		t.Fatalf("the same version builds nothing: %v %v", queue.keys, err)
	}
	// The source now finds more, such as the text of files: everything is queued again, though the engine's settings stay.
	source.version = "2"
	if err := ix.Prepare(ctx); err != nil || !slices.Equal(queue.keys, []Key{{"object", "a"}}) {
		t.Errorf("a new version of a source queues every key: %v %v", queue.keys, err)
	}
}

// A search service that lost its data (a new volume, a database that could not be upgraded) is filled again when the
// index is prepared, although the database still records the version it was built with.
func TestALostIndexIsFilledAgain(t *testing.T) {
	ctx := context.Background()
	engine, queue := &fake{}, &memoryQueue{}
	source := mapSource{"a": "Erste Seite", "b": "Zweite Seite"}
	ix := NewIndexer(engine, queue, "t", quiet(), source)
	if err := ix.Prepare(ctx); err != nil || ix.Drain(ctx) != nil || len(engine.docs) != 2 {
		t.Fatalf("the index is built: %v %v", engine.docs, err)
	}
	if err := engine.Drop(ctx, "t"); err != nil {
		t.Fatal(err)
	}
	if err := ix.Prepare(ctx); err != nil || len(queue.keys) != 2 {
		t.Fatalf("an index that is gone queues every key again: %v %v", queue.keys, err)
	}
	if err := ix.Drain(ctx); err != nil || len(engine.docs) != 2 {
		t.Errorf("the index is full again: %v %v", engine.docs, err)
	}
}

func TestTextParts(t *testing.T) {
	parts := TextParts("Erste  Zeile\nnoch erste\n \t\nZweite\n\n\n", "b7")
	if len(parts) != 2 || parts[0].Piece.Text != "Erste Zeile noch erste" || parts[1].Piece.Text != "Zweite" || parts[1].Anchor != "b7" {
		t.Errorf("one part per paragraph, spaces made single: %+v", parts)
	}
	if sections := Sections(parts); len(sections) != 1 || sections[0].Text != "Erste Zeile noch erste Zweite" {
		t.Errorf("plain text makes one section while it is short: %+v", sections)
	}
}

// An index lost or reset while UnderDoc runs is noticed by its mark and filled again, without a restart (T-23).
func TestCheckNoticesALostIndex(t *testing.T) {
	ctx := context.Background()
	engine, queue := &fake{}, &memoryQueue{}
	source := mapSource{"a": "Erste Seite", "b": "Zweite Seite"}
	var logged strings.Builder
	ix := NewIndexer(engine, queue, "t", slog.New(slog.NewTextHandler(&logged, nil)), source)
	if err := ix.Prepare(ctx); err != nil || ix.Drain(ctx) != nil || len(engine.docs) != 2 {
		t.Fatalf("the index is built: %v %v", engine.docs, err)
	}
	if engine.mark == "" || queue.versions["fake/t/mark"] != engine.mark {
		t.Fatalf("a built index has the mark the queue keeps: %q %v", engine.mark, queue.versions)
	}
	marks := engine.marks
	if err := ix.Check(ctx); err != nil || len(queue.keys) != 0 || engine.marks != marks {
		t.Fatalf("an index with its mark is left as it is: %v %d %v", queue.keys, engine.marks, err)
	}
	// Dropped under the running indexer.
	_ = engine.Drop(ctx, "t")
	if err := ix.Check(ctx); err != nil || len(queue.keys) != 2 {
		t.Fatalf("a dropped index queues every key again: %v %v", queue.keys, err)
	}
	if err := ix.Drain(ctx); err != nil || len(engine.docs) != 2 {
		t.Errorf("the index is full again: %v %v", engine.docs, err)
	}
	if !strings.Contains(logged.String(), "search index lost or reset") {
		t.Errorf("the rebuild is told in the log: %s", logged.String())
	}
	// Restored from an older state: the records of a page are missing and the mark is an older one. The engine's own
	// Prepare sees nothing wrong, since the index is there and not empty.
	mark := engine.mark
	_ = engine.Replace(ctx, "t", []Key{{"object", "b"}}, nil)
	engine.mark = "older"
	if err := ix.Check(ctx); err != nil || ix.Drain(ctx) != nil || len(engine.docs) != 2 {
		t.Errorf("an index of an older state is filled again: %v %v", engine.docs, err)
	}
	if engine.mark == mark || engine.mark != queue.versions["fake/t/mark"] {
		t.Errorf("after the rebuild the index has a new mark, the queue keeps it: %q %q", engine.mark, queue.versions["fake/t/mark"])
	}
	// The search service fails: the check fails with it, and nothing is queued.
	engine.fail = errors.New("down")
	if err := ix.Check(ctx); err == nil || len(queue.keys) != 0 {
		t.Errorf("a service that does not answer is an error, not a lost index: %v %v", queue.keys, err)
	}
}

// An index built before marks came gets one without being built again.
func TestAnIndexWithoutMarkIsNotBuiltAgain(t *testing.T) {
	ctx := context.Background()
	engine, queue := &fake{}, &memoryQueue{}
	ix := NewIndexer(engine, queue, "t", quiet(), mapSource{"a": "Erste Seite"})
	if err := ix.Prepare(ctx); err != nil || ix.Drain(ctx) != nil {
		t.Fatal(err)
	}
	delete(queue.versions, "fake/t/mark")
	engine.mark = ""
	if err := ix.Prepare(ctx); err != nil || len(queue.keys) != 0 || engine.mark == "" || queue.versions["fake/t/mark"] != engine.mark {
		t.Errorf("the index is marked, not built again: %v %q %v %v", queue.keys, engine.mark, queue.versions, err)
	}
}

// Two instances of UnderDoc that find the same index lost give it the same mark, so neither takes it for lost again.
func TestTwoInstancesAgreeOnTheMark(t *testing.T) {
	ctx := context.Background()
	engine, queue := &fake{}, &memoryQueue{}
	source := mapSource{"a": "Erste Seite"}
	one, two := NewIndexer(engine, queue, "t", quiet(), source), NewIndexer(engine, queue, "t", quiet(), source)
	if err := one.Prepare(ctx); err != nil || one.Drain(ctx) != nil {
		t.Fatal(err)
	}
	before := queue.versions["fake/t/mark"]
	_ = engine.Drop(ctx, "t")
	if err := one.Check(ctx); err != nil {
		t.Fatal(err)
	}
	first := engine.mark
	// two found the index lost too, before one marked it again: it acts on the state both read.
	queue.versions["fake/t/mark"], engine.mark = before, ""
	if err := two.Check(ctx); err != nil || engine.mark != first {
		t.Errorf("the second instance gives the index the same mark: %q, want %q (%v)", engine.mark, first, err)
	}
	queue.keys = nil
	if err := one.Check(ctx); err != nil || len(queue.keys) != 0 {
		t.Errorf("then neither takes it for lost again: %v %v", queue.keys, err)
	}
}

// What search learns from (T-25): queries made alike, codes never, typing on is no reformulation, and a synonym of the
// whole query or of one word.
func TestLearnQueries(t *testing.T) {
	if got := LearnQuery("  Kasse   Öffnen "); got != "kasse öffnen" {
		t.Errorf("lower case, single spaces: %q", got)
	}
	if LearnQuery("x") != "" || LearnQuery(strings.Repeat("a", 81)) != "" {
		t.Error("too short and too long are not kept")
	}
	for q, want := range map[string]bool{"kasse": true, "e-1042": false, "terminal e-1042": false, "123 456": false, "a b c d e f": false} {
		if Learnable(q) != want {
			t.Errorf("Learnable(%q) = %v", q, !want)
		}
	}
	if !Refines("druck", "drucker") || !Refines("drucker treiber", "drucker") || Refines("kasse", "kassa") {
		t.Error("typing on and adding words refine; another word does not")
	}
	synonyms := [][2]string{{"kasse öffnen", "kassa aufsperren"}, {"kasse", "kassa"}, {"öffnen", "aufsperren"}, {"kasse", "e-1042"}}
	also, from := Also("kasse öffnen", synonyms)
	if !slices.Equal(also, []string{"kassa aufsperren", "kassa öffnen"}) || !slices.Equal(from, []int{0, 1}) {
		t.Errorf("the whole query, then a word, at most two: %v %v", also, from)
	}
	if also, _ := Also("kasse", [][2]string{{"kasse", "e-1042"}, {"kasse", "kasse"}}); len(also) != 0 {
		t.Errorf("never a code, never the query itself: %v", also)
	}
	if also, _ := Also("e-1042", [][2]string{{"e-1042", "kasse"}}); len(also) != 0 {
		t.Errorf("a code stays exact: %v", also)
	}
	if keys := LearnKeys("kasse öffnen kasse"); !slices.Equal(keys, []string{"kasse öffnen kasse", "kasse", "öffnen"}) {
		t.Errorf("the query and each word once: %v", keys)
	}
}

// The learned synonyms of a request are searched after it, with the same readers and filters; their hits say so.
func TestAlsoSearchesTheSynonyms(t *testing.T) {
	engine := &fake{}
	load(engine, map[string][2]string{"a": {"Kassenhandbuch", "Die Kasse"}})
	b := Doc{Object: "b", Type: TypePage, Title: "Handbuch", Body: "Die Kassa im Laden", Readers: []string{Everyone}, Source: "object", Key: "b", ID: DocID(Key{"object", "b"}, 0)}
	b.Prepare()
	_ = engine.Replace(context.Background(), "t", []Key{{"object", "b"}}, []Doc{b})
	service := NewService(engine, nil, "t", quiet())
	result, err := service.Search(context.Background(), Request{Text: "kasse", Account: "anna", Groups: []string{"g"}, Also: []string{"kassa"},
		Filters: Filters{Types: []string{TypePage}}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range result.Hits {
		got = append(got, h.Object+"/"+h.Via)
	}
	if !slices.Equal(got, []string{"a/", "b/kassa"}) {
		t.Errorf("the query's own hits first, then the synonym's, marked: %v", got)
	}
	last := engine.queries[len(engine.queries)-1]
	if last.Text != "kassa" || !slices.Contains(last.Readers, ReaderGroup("g")) || !slices.Equal(last.Filters.Types, []string{TypePage}) {
		t.Errorf("the synonym is searched as the reader, with the filters: %+v", last)
	}
	if result.Facets[FacetType][TypePage] != 1 {
		t.Errorf("its hits count in the filters: %v", result.Facets)
	}
	result, _ = service.Search(context.Background(), Request{Text: "kasse", Account: "anna", Also: []string{"kassa"}, Limit: 1})
	if len(result.Hits) != 1 || result.Hits[0].Via != "" {
		t.Errorf("the limit holds: %+v", result.Hits)
	}
	// A second hit of the synonym beyond the limit is neither shown nor counted.
	c := b
	c.Object, c.Key, c.ID = "c", "c", DocID(Key{"object", "c"}, 0)
	_ = engine.Replace(context.Background(), "t", []Key{{"object", "c"}}, []Doc{c})
	result, _ = service.Search(context.Background(), Request{Text: "kasse", Account: "anna", Also: []string{"kassa"}, Limit: 2})
	if len(result.Hits) != 2 || result.Facets[FacetType][TypePage] != 1 {
		t.Errorf("only what is shown counts: %+v %v", result.Hits, result.Facets)
	}
}
