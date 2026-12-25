package i18n

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadAndT(t *testing.T) {
	fsys := fstest.MapFS{
		"i18n/de.json":  {Data: []byte(`{"greet": "Hallo {name}, {name}!", "plain": "Text", "two": "{a} und {b}"}`)},
		"i18n/bad.json": {Data: []byte(`{"greet": `)},
	}
	c, err := Load(fsys, "de")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		key  string
		args []string
		want string
	}{
		{"plain", nil, "Text"},
		{"greet", []string{"name", "Ada"}, "Hallo Ada, Ada!"},
		{"two", []string{"a", "1", "b", "2"}, "1 und 2"},
		{"two", []string{"a", "1"}, "1 und {b}"}, // a missing value stays visible
		{"two", []string{"a"}, "{a} und {b}"},    // odd args are ignored
		{"missing.key", nil, "missing.key"},
	}
	for _, tt := range tests {
		if got := c.T(tt.key, tt.args...); got != tt.want {
			t.Errorf("T(%q, %v) = %q, want %q", tt.key, tt.args, got, tt.want)
		}
	}
	if _, err := Load(fsys, "bad"); err == nil {
		t.Error("Load(bad): want error for broken JSON")
	}
	if _, err := Load(fsys, "xx"); err == nil {
		t.Error("Load(xx): want error for a missing language")
	}
}

func TestLoadFor(t *testing.T) {
	fsys := fstest.MapFS{
		"i18n/de.json":         {Data: []byte(`{"reveal": "Im Finder zeigen", "next": "Nächste um {time}", "plain": "Text"}`)},
		"i18n/de.windows.json": {Data: []byte(`{"reveal": "Im Explorer zeigen", "next": "Nächste Karte um {time}"}`)},
		"i18n/xx.json":         {Data: []byte(`{"a": "A {n}"}`)},
		"i18n/xx.windows.json": {Data: []byte(`{"a": "A", "b": "B"}`)},
		"i18n/yy.json":         {Data: []byte(`{"a": "A"}`)},
		"i18n/yy.windows.json": {Data: []byte(`{"a": `)},
	}
	win, err := LoadFor(fsys, "de", "windows")
	if err != nil {
		t.Fatal(err)
	}
	if got := win.T("reveal"); got != "Im Explorer zeigen" {
		t.Errorf("windows reveal = %q", got)
	}
	if got := win.T("next", "time", "14:00"); got != "Nächste Karte um 14:00" {
		t.Errorf("windows next = %q", got)
	}
	if got := win.T("plain"); got != "Text" {
		t.Errorf("windows plain = %q", got)
	}
	mac, err := LoadFor(fsys, "de", "darwin")
	if err != nil {
		t.Fatal(err)
	}
	if got := mac.T("reveal"); got != "Im Finder zeigen" {
		t.Errorf("darwin reveal = %q", got)
	}
	if _, err := LoadFor(fsys, "xx", "windows"); err == nil ||
		!strings.Contains(err.Error(), `"b" is not a key`) || !strings.Contains(err.Error(), `"a": placeholders`) {
		t.Errorf("bad overlay: err = %v", err)
	}
	if _, err := LoadFor(fsys, "yy", "windows"); err == nil {
		t.Error("broken overlay JSON loaded")
	}
	if _, err := LoadFor(fsys, "zz", "windows"); err == nil {
		t.Error("missing base file loaded")
	}
}
