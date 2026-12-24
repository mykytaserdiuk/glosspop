// Package i18n holds the UI texts. They live in frontend/i18n/<lang>.json as
// flat key → text pairs with placeholders like {time}; the Go menus and
// dialogs and the web pages read the same file.
package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// DefaultLang is the language of the UI texts.
// TODO(open-question #7): only German exists so far; choosing the UI
// language (setting, system language) is decided later (idea.md §11).
const DefaultLang = "de"

// Catalog maps text keys to the texts of one language.
type Catalog map[string]string

// Load reads i18n/<lang>.json from fsys.
func Load(fsys fs.FS, lang string) (Catalog, error) {
	data, err := fs.ReadFile(fsys, "i18n/"+lang+".json")
	if err != nil {
		return nil, fmt.Errorf("load texts %s: %w", lang, err)
	}
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("load texts %s: %w", lang, err)
	}
	return c, nil
}

// T returns the text for key with each {name} replaced; args are name,
// value pairs. A missing key returns the key itself, so a gap is visible
// instead of an empty label.
func (c Catalog) T(key string, args ...string) string {
	s, ok := c[key]
	if !ok {
		return key
	}
	for i := 0; i+1 < len(args); i += 2 {
		s = strings.ReplaceAll(s, "{"+args[i]+"}", args[i+1])
	}
	return s
}
