package verben

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

func parseFixture(t *testing.T, verb string) Entry {
	t.Helper()
	f, err := os.Open("testdata/" + verb + ".htm")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	e, err := Parse(f, verb)
	if err != nil {
		t.Fatalf("Parse(%s): %v", verb, err)
	}
	return e
}

func TestParse(t *testing.T) {
	tests := []struct {
		verb      string
		reflexive bool
		preps     []Preposition
		uk, en    []string
	}{
		{
			verb: "warten",
			preps: []Preposition{
				{"auf", CaseDative}, {"von", CaseDative}, {"auf", CaseAccusative}, {"mit", CaseDative},
			},
			uk: []string{"очікувати", "чекати", "обслуговувати", "технічно обслуговувати"},
			en: []string{"wait", "maintain", "attend", "await", "hang about", "hang on", "hold", "hold off (on) doing"},
		},
		{
			verb:      "freuen",
			reflexive: true,
			preps: []Preposition{
				{"über", CaseAccusative}, {"für", CaseAccusative}, {"auf", CaseAccusative},
				{"an", CaseDative}, {"mit", CaseDative},
			},
			uk: []string{"радіти", "бути в захваті", "бути радісним", "ощасливити", "приносити комусь радість", "тішити", "радість", "очікування"},
			en: []string{"be glad", "delight", "rejoice", "be pleased", "joy", "look forward to", "please", "anticipation"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.verb, func(t *testing.T) {
			e := parseFixture(t, tt.verb)
			if e.Verb != tt.verb || e.CEFRLevel != "A1" || e.Reflexive != tt.reflexive {
				t.Errorf("verb %q, cefr %q, reflexive %v", e.Verb, e.CEFRLevel, e.Reflexive)
			}
			// The later "zu+D" paragraph of the fixture must not count.
			if !reflect.DeepEqual(e.Prepositions, tt.preps) {
				t.Errorf("prepositions = %v, want %v", e.Prepositions, tt.preps)
			}
			if !reflect.DeepEqual(e.Translations["uk"], tt.uk) {
				t.Errorf("uk = %q, want %q", e.Translations["uk"], tt.uk)
			}
			if !reflect.DeepEqual(e.Translations["en"], tt.en) {
				t.Errorf("en = %q, want %q (without the trailing ...)", e.Translations["en"], tt.en)
			}
		})
	}
}

func TestParseFirstListPerLanguage(t *testing.T) {
	page := `<span class="bZrt" title="x"> B2</span>
<dl><dd lang="uk"><span class="wLng"><img alt="Ukrainisch">&nbsp;</span><span>чекати, чекати, очікувати</span></dd></dl>
<dl><dd lang="uk"><span class="wLng"><img alt="Ukrainisch">&nbsp;</span><span>інше</span></dd></dl>`
	e, err := Parse(strings.NewReader(page), "warten")
	if err != nil {
		t.Fatal(err)
	}
	if e.CEFRLevel != "B2" || len(e.Prepositions) != 0 {
		t.Errorf("cefr %q, prepositions %v", e.CEFRLevel, e.Prepositions)
	}
	if want := []string{"чекати", "очікувати"}; !reflect.DeepEqual(e.Translations["uk"], want) {
		t.Errorf("uk = %q, want %q", e.Translations["uk"], want)
	}
}

func TestParseNotFound(t *testing.T) {
	_, err := Parse(strings.NewReader("<html><body>Keine Ergebnisse</body></html>"), "xyz")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestNormalizeVerb(t *testing.T) {
	tests := []struct {
		in        string
		verb      string
		reflexive bool
		ok        bool
	}{
		{"warten", "warten", false, true},
		{"  Warten ", "warten", false, true},
		{"sich freuen", "freuen", true, true},
		{"ärgern", "ärgern", false, true},
		{"", "", false, false},
		{"warten auf", "", false, false},
		{"../etc", "", false, false},
		{"wart3n", "", false, false},
		{"sich", "", false, false},
	}
	for _, tt := range tests {
		verb, refl, err := NormalizeVerb(tt.in)
		if tt.ok != (err == nil) || verb != tt.verb || refl != tt.reflexive {
			t.Errorf("NormalizeVerb(%q) = %q, %v, %v", tt.in, verb, refl, err)
		}
		if !tt.ok && !errors.Is(err, ErrInvalidVerb) {
			t.Errorf("NormalizeVerb(%q) err = %v, want ErrInvalidVerb", tt.in, err)
		}
	}
}

func TestPageURL(t *testing.T) {
	if got, want := PageURL("https://www.verben.de/", "ärgern"), "https://www.verben.de/verben/%C3%A4rgern.htm"; got != want {
		t.Errorf("PageURL = %q, want %q", got, want)
	}
}

func TestClientLookup(t *testing.T) {
	page, err := os.ReadFile("testdata/freuen.htm")
	if err != nil {
		t.Fatal(err)
	}
	var gotAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAgent = r.UserAgent()
		switch r.URL.Path {
		case "/verben/freuen.htm":
			_, _ = w.Write(page)
		case "/verben/kaputt.htm":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL, UserAgent: "GlossPop/test"}
	ctx := context.Background()

	e, err := c.Lookup(ctx, "sich freuen")
	if err != nil {
		t.Fatal(err)
	}
	if !e.Reflexive || e.URL != srv.URL+"/verben/freuen.htm" || len(e.Prepositions) != 5 || gotAgent != "GlossPop/test" {
		t.Errorf("entry = %+v, agent %q", e, gotAgent)
	}
	if _, err := c.Lookup(ctx, "gibtsnicht"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown verb: err = %v, want ErrNotFound", err)
	}
	if _, err := c.Lookup(ctx, "kaputt"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("server error: err = %v", err)
	}
	if _, err := c.Lookup(ctx, "warten auf"); !errors.Is(err, ErrInvalidVerb) {
		t.Errorf("phrase: err = %v, want ErrInvalidVerb", err)
	}
}

func TestParseWord(t *testing.T) {
	tests := []struct {
		file    string
		kind    Kind
		article string
		uk, en  []string
	}{
		{"Haus", KindNoun, "das",
			[]string{"будинок", "дім", "житло", "аристократія", "дворянство", "домівка", "законодавчий орган представництва народу", "знак зодіаку"},
			[]string{"house", "home", "shell", "aristocratic family", "building", "critter", "slugger", "domicile"}},
		{"schnell", KindAdjective, "",
			[]string{"швидкий", "спритний"},
			[]string{"fast", "quick", "rapid", "just", "swift", "speedy"}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			f, err := os.Open("testdata/" + tt.file + ".htm")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			e, err := ParseWord(f, tt.kind, tt.file)
			if err != nil {
				t.Fatal(err)
			}
			if e.Word != tt.file || e.POS != tt.kind || e.Article != tt.article || e.CEFRLevel != "A1" || e.Verb != "" {
				t.Errorf("word %q, pos %q, article %q, cefr %q, verb %q", e.Word, e.POS, e.Article, e.CEFRLevel, e.Verb)
			}
			if len(e.Prepositions) != 0 {
				t.Errorf("prepositions = %v, want none", e.Prepositions)
			}
			if !reflect.DeepEqual(e.Translations["uk"], tt.uk) {
				t.Errorf("uk = %q, want %q", e.Translations["uk"], tt.uk)
			}
			if !reflect.DeepEqual(e.Translations["en"], tt.en) {
				t.Errorf("en = %q, want %q", e.Translations["en"], tt.en)
			}
		})
	}
}

func TestParseWordVerbKeepsVerbFields(t *testing.T) {
	e := parseFixture(t, "warten")
	if e.Word != "warten" || e.Verb != "warten" || e.POS != KindVerb || e.Article != "" {
		t.Errorf("word %q, verb %q, pos %q, article %q", e.Word, e.Verb, e.POS, e.Article)
	}
}

func TestParseExamples(t *testing.T) {
	e := parseFixture(t, "warten")
	want := []Example{
		{Text: "Ich warte vorne.", Translations: map[string]string{"en": "I'm waiting out front."}},
		{Text: "Tom wartet seit langem.", Translations: map[string]string{"en": "Tom has been waiting a long time."}},
		{Text: "Bitte wartet am Bahnhof auf mich.", Translations: map[string]string{"en": "Please wait for me at the station."}},
		{Text: "Ich warte unten im Café auf dich.", Translations: map[string]string{}},
	}
	if !reflect.DeepEqual(e.Examples, want) {
		t.Errorf("Examples = %#v\nwant %#v", e.Examples, want)
	}
	// A page without the section has no examples, not nil (JSON: []).
	if e := parseFixture(t, "Haus"); e.Examples == nil || len(e.Examples) != 0 {
		t.Errorf("Haus: Examples = %#v, want empty", e.Examples)
	}
}

func TestParseExamplesLimits(t *testing.T) {
	long := strings.Repeat("sehr ", 70) + "lang."
	page := `<h2 class="wG rNt">Beispielsätze</h2><ul>` +
		`<li>Ich warte.<br><span><img src="/bedeutungenweb/en.svg">&nbsp;I wait.</span></li>` +
		`<li>Ich warte.<br></li>` + // duplicate
		`<li>` + long + `<br></li>` + // too long
		`<li> <br></li>` + // empty
		`</ul><ul><li>Not an example.</li></ul>`
	got := parseExamples(page)
	want := []Example{{Text: "Ich warte.", Translations: map[string]string{"en": "I wait."}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseExamples = %#v, want %#v", got, want)
	}
	var many strings.Builder
	many.WriteString(`<h2>Beispielsätze</h2><ul>`)
	for i := range 30 {
		fmt.Fprintf(&many, "<li>Satz %d.</li>", i)
	}
	many.WriteString("</ul>")
	if n := len(parseExamples(many.String())); n != maxExamples {
		t.Errorf("%d examples, want at most %d", n, maxExamples)
	}
	// A heading without a list of its own does not borrow the next section's.
	other := `<h2>Beispielsätze</h2><p>Keine.</p><h2>Synonyme</h2><ul><li>harren</li></ul>`
	if got := parseExamples(other); len(got) != 0 {
		t.Errorf("parseExamples without own list = %#v, want none", got)
	}
}

func TestNormalizeWord(t *testing.T) {
	noun := func(w string) Candidate { return Candidate{KindNoun, w} }
	verb := func(w string) Candidate { return Candidate{KindVerb, w} }
	adj := func(w string) Candidate { return Candidate{KindAdjective, w} }
	tests := []struct {
		in   string
		want []Candidate // nil: invalid
	}{
		{"haus", []Candidate{verb("haus"), adj("haus"), noun("Haus")}},
		{" Haus ", []Candidate{noun("Haus"), verb("haus"), adj("haus")}},
		{"das Haus", []Candidate{noun("Haus")}},
		{"Die katze", []Candidate{noun("Katze")}},
		{"sich freuen", []Candidate{verb("freuen")}},
		{"schnell", []Candidate{verb("schnell"), adj("schnell"), noun("Schnell")}},
		{"äpfel", []Candidate{verb("äpfel"), adj("äpfel"), noun("Äpfel")}},
		{"E-Mail", []Candidate{noun("E-Mail"), verb("e-mail"), adj("e-mail")}},
		{"die U-Bahn", []Candidate{noun("U-Bahn")}},
		{"t-Shirt", []Candidate{noun("T-Shirt"), verb("t-shirt"), adj("t-shirt")}},
		{"HAUS", []Candidate{noun("Haus"), verb("haus"), adj("haus")}},
		{"", nil},
		{"sich", nil},
		{"das große Haus", nil},
		{"warten auf", nil},
		{"../etc", nil},
		{"-haus", nil},
		{"h4us", nil},
		{"der sich", nil},
	}
	for _, tt := range tests {
		got, err := NormalizeWord(tt.in)
		if tt.want == nil {
			if !errors.Is(err, ErrInvalidWord) {
				t.Errorf("NormalizeWord(%q) = %v, %v, want ErrInvalidWord", tt.in, got, err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("NormalizeWord(%q) = %v, %v, want %v", tt.in, got, err, tt.want)
		}
	}
}

func TestWordURL(t *testing.T) {
	if got, want := WordURL("https://www.verben.de/", KindNoun, "Äpfel"), "https://www.verben.de/substantive/%C3%84pfel.htm"; got != want {
		t.Errorf("WordURL = %q, want %q", got, want)
	}
	if got, want := WordURL("https://www.verben.de", KindAdjective, "schnell"), "https://www.verben.de/adjektive/schnell.htm"; got != want {
		t.Errorf("WordURL = %q, want %q", got, want)
	}
}

func TestClientLookupWord(t *testing.T) {
	pages := map[string][]byte{}
	for path, file := range map[string]string{
		"/substantive/Haus.htm": "Haus", "/adjektive/schnell.htm": "schnell", "/verben/freuen.htm": "freuen",
	} {
		b, err := os.ReadFile("testdata/" + file + ".htm")
		if err != nil {
			t.Fatal(err)
		}
		pages[path] = b
	}
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path == "/verben/kaputt.htm" {
			http.Error(w, "boom", http.StatusServiceUnavailable)
			return
		}
		if b, ok := pages[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL}
	ctx := context.Background()

	tests := []struct {
		in      string
		pos     Kind
		word    string
		article string
		refl    bool
		asked   []string
	}{
		{"haus", KindNoun, "Haus", "das", false, []string{"/verben/haus.htm", "/adjektive/haus.htm", "/substantive/Haus.htm"}},
		{"das Haus", KindNoun, "Haus", "das", false, []string{"/substantive/Haus.htm"}},
		{"Schnell", KindAdjective, "schnell", "", false, []string{"/substantive/Schnell.htm", "/verben/schnell.htm", "/adjektive/schnell.htm"}},
		{"sich freuen", KindVerb, "freuen", "", true, []string{"/verben/freuen.htm"}},
	}
	for _, tt := range tests {
		asked = nil
		e, err := c.LookupWord(ctx, tt.in)
		if err != nil {
			t.Errorf("LookupWord(%q): %v", tt.in, err)
			continue
		}
		if e.POS != tt.pos || e.Word != tt.word || e.Article != tt.article || e.Reflexive != tt.refl {
			t.Errorf("LookupWord(%q) = pos %q, word %q, article %q, reflexive %v", tt.in, e.POS, e.Word, e.Article, e.Reflexive)
		}
		if !reflect.DeepEqual(asked, tt.asked) {
			t.Errorf("LookupWord(%q) asked %v, want %v", tt.in, asked, tt.asked)
		}
		if e.URL != srv.URL+tt.asked[len(tt.asked)-1] {
			t.Errorf("LookupWord(%q) URL = %q", tt.in, e.URL)
		}
	}

	asked = nil
	if _, err := c.LookupWord(ctx, "gibtsnicht"); !errors.Is(err, ErrNotFound) || len(asked) != 3 {
		t.Errorf("unknown word: err = %v after %v, want ErrNotFound after 3 pages", err, asked)
	}
	// A server error stops the search instead of trying the next kind.
	asked = nil
	if _, err := c.LookupWord(ctx, "kaputt"); err == nil || errors.Is(err, ErrNotFound) || len(asked) != 1 {
		t.Errorf("server error: err = %v after %v", err, asked)
	}
	if _, err := c.LookupWord(ctx, "zwei Wörter"); !errors.Is(err, ErrInvalidWord) {
		t.Errorf("phrase: err = %v, want ErrInvalidWord", err)
	}
}
