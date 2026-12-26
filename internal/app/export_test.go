package app

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"strings"
	"testing"

	"glosspop/internal/quiz"
	"glosspop/internal/store"
)

func TestWriteWordStatsCSV(t *testing.T) {
	pair := quiz.Pair{Target: "de", Source: "uk"}
	tests := []struct {
		name  string
		words []store.WordStat
		want  string
		n     int
	}{
		{name: "no words", want: "de,uk,deck,shown,correct,wrong,unanswered\n"},
		{
			name: "only shown words, in order, quoted where needed",
			words: []store.WordStat{
				{Target: "der Apfel", Source: "яблуко", Deck: "Basics", Shown: 3, Correct: 1, Wrong: 1, Unanswered: 1},
				{Target: "die Birne", Source: "груша", Deck: "Basics"},
				{Target: "warten auf (+Akk.)", Source: "чекати, на", Deck: `Meine "Verben"`, Shown: 1, Correct: 1},
			},
			want: "de,uk,deck,shown,correct,wrong,unanswered\n" +
				"der Apfel,яблуко,Basics,3,1,1,1\n" +
				"warten auf (+Akk.),\"чекати, на\",\"Meine \"\"Verben\"\"\",1,1,0,0\n",
			n: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			n, err := writeWordStatsCSV(&buf, pair, tt.words)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := strings.CutPrefix(buf.String(), "\uFEFF")
			if !ok {
				t.Errorf("output does not start with a UTF-8 BOM: %q", buf.String())
			}
			if got != tt.want || n != tt.n {
				t.Errorf("writeWordStatsCSV() = %d, %q; want %d, %q", n, got, tt.n, tt.want)
			}
		})
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriteWordStatsCSVError(t *testing.T) {
	words := []store.WordStat{{Target: "a", Source: "b", Deck: "d", Shown: 1}}
	if _, err := writeWordStatsCSV(failWriter{}, quiz.Pair{Target: "de", Source: "en"}, words); err == nil {
		t.Error("writeWordStatsCSV() to a failing writer = nil error")
	}
}

func TestAPIExportWordStats(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	s := f.api.Ctrl.Settings()
	var buf bytes.Buffer
	if n, err := f.api.ExportWordStats(ctx, &buf); err != nil || n != 0 {
		t.Fatalf("ExportWordStats() before any card = %d, %v; want 0 rows", n, err)
	}

	s.DevMode = true
	if err := f.api.Ctrl.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.Close(ctx, "", ReasonEsc); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	n, err := f.api.ExportWordStats(ctx, &buf)
	if err != nil || n != 1 {
		t.Fatalf("ExportWordStats() after one card = %d, %v; want 1 row", n, err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(buf.String(), "\uFEFF"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0][0] != s.TargetLang || rows[0][1] != s.SourceLang || rows[1][3] != "1" || rows[1][6] != "1" {
		t.Errorf("rows = %q, want the header and one word shown once without an answer", rows)
	}
}
