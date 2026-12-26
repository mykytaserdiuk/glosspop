package importer

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	in := "\uFEFF# Starter deck\nDE, uk ,en,image,pos,tags\n" +
		"der Hund,собака | пес|собака,dog,images/dog.png,Noun,tiere|haus\n" +
		"\n" +
		"laufen,бігти,,,verb,\n"
	d, err := Parse(strings.NewReader(in), " basics ")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if d.Name != "basics" || !slices.Equal(d.Languages, []string{"de", "uk", "en"}) {
		t.Fatalf("deck = %q %v, want basics [de uk en]", d.Name, d.Languages)
	}
	if !d.HasImage || !d.HasPOS || !d.HasTags {
		t.Fatalf("special columns not detected: %+v", d)
	}
	if len(d.Entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(d.Entries))
	}

	dog := d.Entries[0]
	if dog.Key != "de:der Hund" || dog.Line != 3 {
		t.Errorf("dog key/line = %q/%d, want de:der Hund/3", dog.Key, dog.Line)
	}
	if !slices.Equal(dog.Terms["uk"], []string{"собака", "пес"}) {
		t.Errorf("dog uk terms = %v, want [собака пес] (trimmed, deduplicated)", dog.Terms["uk"])
	}
	if dog.ImagePath != "images/dog.png" || dog.POS != "noun" || !slices.Equal(dog.Tags, []string{"tiere", "haus"}) {
		t.Errorf("dog extras = %q %q %v", dog.ImagePath, dog.POS, dog.Tags)
	}

	run := d.Entries[1]
	if _, ok := run.Terms["en"]; ok {
		t.Errorf("empty en cell produced terms: %v", run.Terms["en"])
	}
	if run.Line != 5 || run.ImagePath != "" || run.Tags != nil {
		t.Errorf("laufen entry = %+v", run)
	}
}

func TestParsePrepositionPhrases(t *testing.T) {
	in := "de,uk,en,pos\nwarten auf,чекати на,to wait for,verb\nsich freuen über,радіти з,to be happy about,verb\n"
	d, err := Parse(strings.NewReader(in), "prepositions")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(d.Entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(d.Entries))
	}
	if got := d.Entries[0].Terms["de"]; !slices.Equal(got, []string{"warten auf"}) {
		t.Errorf("phrase terms = %v, want [warten auf]", got)
	}
}

func TestParseDelimiters(t *testing.T) {
	for name, in := range map[string]string{
		"semicolon": "de;uk\nder Hund;собака\n",
		"tab":       "de\tuk\nder Hund\tсобака\n",
	} {
		d, err := Parse(strings.NewReader(in), "x")
		if err != nil {
			t.Fatalf("%s: Parse() error = %v", name, err)
		}
		if got := d.Entries[0].Terms["uk"]; !slices.Equal(got, []string{"собака"}) {
			t.Errorf("%s: uk terms = %v", name, got)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty file", "", "empty"},
		{"unknown column", "de,word\nx,y\n", `unknown column "word"`},
		{"no language", "image,pos\na.png,noun\n", "at least one language"},
		{"duplicate column", "de,uk,de\na,b,c\n", "appears twice"},
		{"missing key word", "de,uk\n,собака\n", `column "de" is empty`},
		{"duplicate key", "de,uk\ndie Bank,лавка\ndie Bank,банк\n", "appears again"},
		{"wrong field count", "de,uk\nder Hund,собака,dog\n", "wrong number of fields"},
		{"no entries", "de,uk\n", "no entries"},
		{"image outside folder", "de,image\nder Hund,../secret.png\n", "must be relative"},
		{"absolute image", "de,image\nder Hund,/etc/x.png\n", "must be relative"},
		{"windows-1252", "de,uk\nder Hund,собака\nder K\xe4fer,жук\n", "line 3: the file is not UTF-8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.in), "x")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Parse() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
	if _, err := Parse(strings.NewReader("de\nx\n"), "  "); err == nil {
		t.Fatal("Parse() with empty deck name succeeded")
	}
}

func TestParseCategory(t *testing.T) {
	d, err := Parse(strings.NewReader("de,uk,category\nder Hund,собака,Tiere\nlaufen,бігти,\n"), "x")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !d.HasCategory || d.Entries[0].Category != "Tiere" || d.Entries[1].Category != "" {
		t.Fatalf("category not parsed: has=%v entries=%+v", d.HasCategory, d.Entries)
	}
}

func TestParseCEFRLevel(t *testing.T) {
	d, err := Parse(strings.NewReader("de,uk,cefr_level\nder Hund,собака,a1\nlaufen,бігти,\n"), "x")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !d.HasCEFR || d.Entries[0].CEFRLevel != "A1" || d.Entries[1].CEFRLevel != "" {
		t.Fatalf("cefr_level not parsed: has=%v entries=%+v", d.HasCEFR, d.Entries)
	}
	if _, err := Parse(strings.NewReader("de,uk,cefr_level\nder Hund,собака,D1\n"), "x"); err == nil || !strings.Contains(err.Error(), "cefr_level") {
		t.Fatalf("invalid cefr_level error = %v, want cefr_level error", err)
	}
}

func TestParseCanonicalPOS(t *testing.T) {
	d, err := Parse(strings.NewReader("de,uk,pos\nschnell,швидкий,Adjective\ngern,охоче,adverb\nder Hund,собака,noun\n"), "x")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range d.Entries {
		got = append(got, e.POS)
	}
	if want := []string{"adj", "adv", "noun"}; !slices.Equal(got, want) {
		t.Fatalf("POS = %q, want %q", got, want)
	}
}

func TestParseExamples(t *testing.T) {
	in := "de,uk,en,cefr_level,example_de,example_uk,example_en,example_level\n" +
		"der Hund,собака,dog,A1,\"Der Hund schläft.|Der  Hund bellt, laut.\",Собака спить.|,The dog sleeps.|The dog barks loudly.,|b1\n" +
		"die Katze,кішка,cat,A2,,,,\n"
	d, err := Parse(strings.NewReader(in), "x")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !slices.Equal(d.ExampleLangs, []string{"de", "uk", "en"}) || !d.HasExampleLevel {
		t.Fatalf("example columns = %v level=%v", d.ExampleLangs, d.HasExampleLevel)
	}
	if !slices.Equal(d.Languages, []string{"de", "uk", "en"}) {
		t.Fatalf("languages = %v, example columns must not count as languages", d.Languages)
	}
	want := []Example{
		{Lang: "de", Text: "Der Hund schläft.", CEFRLevel: "A1",
			Translations: map[string]string{"uk": "Собака спить.", "en": "The dog sleeps."}},
		{Lang: "de", Text: "Der Hund bellt, laut.", CEFRLevel: "B1",
			Translations: map[string]string{"en": "The dog barks loudly."}},
	}
	if got := d.Entries[0].Examples; !reflect.DeepEqual(got, want) {
		t.Errorf("examples = %+v,\nwant %+v", got, want)
	}
	if got := d.Entries[1].Examples; got != nil {
		t.Errorf("row without sentences: examples = %+v, want none", got)
	}

	plain, err := Parse(strings.NewReader("de,uk\nder Hund,собака\n"), "x")
	if err != nil {
		t.Fatal(err)
	}
	if plain.ExampleLangs != nil || plain.Entries[0].Examples != nil {
		t.Errorf("file without example columns: %v %+v", plain.ExampleLangs, plain.Entries[0].Examples)
	}
}

func TestParseExampleErrors(t *testing.T) {
	long := strings.Repeat("a", MaxExampleRunes+1)
	many := strings.TrimSuffix(strings.Repeat("Satz.|", MaxExamples+1), "|")
	tests := []struct {
		name, in, want string
	}{
		{"translation count", "de,example_de,example_uk\nx,A.|B.,А.\n", "1 translations for 2 sentences"},
		{"translation without sentence", "de,example_de,example_uk\nx,,А.\n", "has no sentence"},
		{"level without sentence", "de,example_de,example_level\nx,,A1\n", "has no sentence"},
		{"level count", "de,example_de,example_level\nx,A.|B.,A1\n", "1 entries for 2 sentences"},
		{"invalid level", "de,example_de,example_level\nx,A.,Z9\n", `example_level "Z9"`},
		{"empty sentence", "de,example_de\nx,A.||B.\n", "sentence 2 is empty"},
		{"too long", "de,example_de\nx," + long + "\n", "longer than"},
		{"too many", "de,example_de\nx," + many + "\n", "at most 10"},
		{"level without example column", "de,example_level\nx,A1\n", "needs an example column"},
		{"unknown example column", "de,example_xyz\nx,A.\n", `unknown column "example_xyz"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.in), "x")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Parse() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestParseNotes(t *testing.T) {
	d, err := Parse(strings.NewReader("de,uk,note_uk\nnachhaltig,сталий|екологічний,\"про розвиток, ресурси\"\nlaufen,бігти,\n"), "x")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(d.NoteLangs) != 1 || d.NoteLangs[0] != "uk" {
		t.Fatalf("NoteLangs = %v, want [uk]", d.NoteLangs)
	}
	if got := d.Entries[0].Notes["uk"]; got != "про розвиток, ресурси" {
		t.Fatalf("note = %q", got)
	}
	if n, ok := d.Entries[1].Notes["uk"]; !ok || n != "" {
		t.Fatalf("empty note = %q, %v; want present and empty (removes the gloss)", n, ok)
	}
	for _, tt := range []struct{ in, want string }{
		{"de,note_uk\nx,y\n", "note_uk needs the language column uk"},
		{"de,uk,note_uk\nx,y," + strings.Repeat("я", MaxNoteRunes+1) + "\n", "longer than"},
	} {
		if _, err := Parse(strings.NewReader(tt.in), "x"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Parse(%q) error = %v, want %q", tt.in[:12], err, tt.want)
		}
	}
}
