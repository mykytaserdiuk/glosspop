// Package i18n holds the UI texts. They live in frontend/i18n/<lang>.json as
// flat key → text pairs with placeholders like {time}; the Go menus and
// dialogs and the web pages read the same file.
package i18n

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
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

// LoadFor reads i18n/<lang>.json and then i18n/<lang>.<goos>.json, if that
// exists: texts that name things of one OS ("Finder", "Menüleiste") are
// replaced there, e.g. by "Explorer" and "Infobereich" in de.windows.json.
// An overlay may only replace keys of the base file, with the same
// placeholders.
func LoadFor(fsys fs.FS, lang, goos string) (Catalog, error) {
	c, err := Load(fsys, lang)
	if err != nil {
		return nil, err
	}
	name := "i18n/" + lang + "." + goos + ".json"
	data, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load texts %s: %w", name, err)
	}
	var overlay Catalog
	if err := json.Unmarshal(data, &overlay); err != nil {
		return nil, fmt.Errorf("load texts %s: %w", name, err)
	}
	if err := CheckOverlay(c, overlay); err != nil {
		return nil, fmt.Errorf("load texts %s: %w", name, err)
	}
	for k, v := range overlay {
		c[k] = v
	}
	return c, nil
}

var placeholder = regexp.MustCompile(`\{[a-z_]+\}`)

// CheckOverlay reports keys of overlay that base lacks or whose
// placeholders differ from the base text.
func CheckOverlay(base, overlay Catalog) error {
	var errs []error
	for k, v := range overlay {
		b, ok := base[k]
		if !ok {
			errs = append(errs, fmt.Errorf("%q is not a key of the base texts", k))
			continue
		}
		if !slices.Equal(placeholders(b), placeholders(v)) {
			errs = append(errs, fmt.Errorf("%q: placeholders %v, base text has %v", k, placeholders(v), placeholders(b)))
		}
	}
	return errors.Join(errs...)
}

func placeholders(s string) []string {
	p := placeholder.FindAllString(s, -1)
	slices.Sort(p)
	return slices.Compact(p)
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
