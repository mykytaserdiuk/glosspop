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
