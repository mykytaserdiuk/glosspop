package verben

import (
	"context"
	"errors"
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
