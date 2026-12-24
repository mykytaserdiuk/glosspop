package i18n

import (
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
