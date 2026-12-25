//go:build live

// Checks the parser against the real site; not part of make check:
//
//	go test -tags live -v ./internal/verben/
package verben

import (
	"context"
	"errors"
	"testing"
)

func TestLiveLookup(t *testing.T) {
	c := &Client{UserAgent: "GlossPop/dev"}
	ctx := context.Background()
	for _, v := range []string{"warten", "sich freuen", "ärgern", "denken"} {
		e, err := c.Lookup(ctx, v)
		if err != nil {
			t.Errorf("%s: %v", v, err)
			continue
		}
		t.Logf("%s: cefr=%s reflexive=%v prepositions=%v uk=%q en=%q",
			v, e.CEFRLevel, e.Reflexive, e.Prepositions, e.Translations["uk"], e.Translations["en"])
		if e.CEFRLevel == "" || len(e.Prepositions) == 0 || len(e.Translations["uk"]) == 0 {
			t.Errorf("%s: incomplete entry %+v (has the page layout changed?)", v, e)
		}
	}
	if _, err := c.Lookup(ctx, "gibtsnichtxyz"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown verb: err = %v, want ErrNotFound", err)
	}
}

func TestLiveLookupWord(t *testing.T) {
	c := &Client{UserAgent: "GlossPop/dev"}
	ctx := context.Background()
	for _, tt := range []struct {
		in      string
		pos     Kind
		article string
	}{
		{"Haus", KindNoun, "das"},
		{"katze", KindNoun, "die"},
		{"schnell", KindAdjective, ""},
	} {
		e, err := c.LookupWord(ctx, tt.in)
		if err != nil {
			t.Errorf("%s: %v", tt.in, err)
			continue
		}
		t.Logf("%s: pos=%s article=%q cefr=%s uk=%q", tt.in, e.POS, e.Article, e.CEFRLevel, e.Translations["uk"])
		if e.POS != tt.pos || e.Article != tt.article || e.CEFRLevel == "" || len(e.Translations["uk"]) == 0 {
			t.Errorf("%s: unexpected entry %+v (has the page layout changed?)", tt.in, e)
		}
	}
}
