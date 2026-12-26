package main

import (
	"testing"

	"glosspop/internal/quiz"
	"glosspop/internal/settings"
)

func TestCardHeightMakesRoomForHints(t *testing.T) {
	plain := quiz.Card{Options: make([]quiz.Option, 4)}
	base := cardHeight(plain, settings.SizeMedium)
	if base != 230 {
		t.Fatalf("plain card height = %d, want 230", base)
	}
	explain := plain
	explain.Explain = true
	if got := cardHeight(explain, settings.SizeMedium); got != base+2*sublineHeight {
		t.Fatalf("card with explanation = %d, want %d", got, base+2*sublineHeight)
	}
	hinted := quiz.Card{Options: []quiz.Option{{Hint: "a"}, {Hint: "b"}, {Hint: "c"}}, Context: &quiz.Context{Before: "x"}}
	if got, want := cardHeight(hinted, settings.SizeMedium), 150+2*40+contextHeight+2*sublineHeight; got != want {
		t.Fatalf("hinted card height = %d, want %d", got, want)
	}
}
