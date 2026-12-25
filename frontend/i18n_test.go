package frontend

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"glosspop/internal/i18n"
)

// Keys built at runtime ("weekday." + n, "lang." + code, …) count as used
// when their prefix appears here.
var dynamicPrefixes = []string{"weekday.", "lang.", "pos.", "update.why_"}

var (
	attrKey  = regexp.MustCompile(`data-i18n(?:-html)?="([^"]+)"`)
	attrSpec = regexp.MustCompile(`data-i18n-attr="([^"]+)"`)
	jsKey    = regexp.MustCompile(`\bt\("([^"]+)"`)
	jsPlural = regexp.MustCompile(`\btn\("([^"]+)"`)
	goKey    = regexp.MustCompile(`\.T\("([^"]+)"`)
	goLabel  = regexp.MustCompile(`"(update\.why_[a-z_]+)"`)
	literal  = regexp.MustCompile(`"([a-z]+\.[\w.-]+)"`) // e.g. t(ok ? "a.b" : "a.c")
)

// TestTextKeys checks that every text key the pages and the Go code use
// exists in de.json, and that de.json holds no unused texts.
func TestTextKeys(t *testing.T) {
	cat, err := i18n.Load(FS, i18n.DefaultLang)
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	need := func(where, key string) {
		if strings.HasSuffix(key, ".") { // t("weekday." + n): see dynamicPrefixes
			return
		}
		used[key] = true
		if _, ok := cat[key]; !ok {
			t.Errorf("%s: text %q missing in de.json", where, key)
		}
	}
	plural := func(where, key string) {
		for k := range cat {
			if strings.HasPrefix(k, key+".") {
				used[k] = true
			}
		}
		if _, ok := cat[key+".other"]; !ok {
			t.Errorf("%s: plural text %q.other missing in de.json", where, key)
		}
	}

	err = fs.WalkDir(FS, ".", func(path string, d fs.DirEntry, err error) error {
		// Skip the catalog itself (every key in de.json would count as used)
		// and its loader.
		if err != nil || d.IsDir() || strings.HasPrefix(path, "i18n/") {
			return err
		}
		data, err := fs.ReadFile(FS, path)
		if err != nil {
			return err
		}
		src := string(data)
		for _, m := range attrKey.FindAllStringSubmatch(src, -1) {
			need(path, m[1])
		}
		for _, m := range attrSpec.FindAllStringSubmatch(src, -1) {
			for _, pair := range strings.Split(m[1], ";") {
				_, key, ok := strings.Cut(pair, ":")
				if !ok {
					t.Errorf("%s: bad data-i18n-attr %q", path, m[1])
					continue
				}
				need(path, key)
			}
		}
		for _, m := range jsKey.FindAllStringSubmatch(src, -1) {
			need(path, m[1])
		}
		for _, m := range jsPlural.FindAllStringSubmatch(src, -1) {
			plural(path, m[1])
		}
		markLiterals(src, cat, used)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Go code outside this package: the menu bar, dialogs and the API.
	for _, dir := range []string{"../cmd/glosspop", "../internal/app"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range goKey.FindAllStringSubmatch(string(data), -1) {
				need(f, m[1])
			}
			for _, m := range goLabel.FindAllStringSubmatch(string(data), -1) {
				need(f, m[1])
			}
			markLiterals(string(data), cat, used)
		}
	}

	for key := range cat {
		dynamic := slices.ContainsFunc(dynamicPrefixes, func(p string) bool { return strings.HasPrefix(key, p) })
		if !used[key] && !dynamic {
			t.Errorf("de.json: text %q is not used", key)
		}
	}
}

// markLiterals counts string literals that are text keys as used.
func markLiterals(src string, cat i18n.Catalog, used map[string]bool) {
	for _, m := range literal.FindAllStringSubmatch(src, -1) {
		if _, ok := cat[m[1]]; ok {
			used[m[1]] = true
		}
	}
}

// TestTextOverlays checks the OS overlays (i18n/de.windows.json, …): they
// only replace existing texts, keep their placeholders and add no markup.
func TestTextOverlays(t *testing.T) {
	base, err := i18n.Load(FS, i18n.DefaultLang)
	if err != nil {
		t.Fatal(err)
	}
	overlays, err := fs.Glob(FS, "i18n/"+i18n.DefaultLang+".*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(overlays) == 0 {
		t.Fatal("no overlay found, expected at least de.windows.json")
	}
	allowed := regexp.MustCompile(`</?span(?: class="mono")?>`)
	for _, name := range overlays {
		goos := strings.TrimSuffix(strings.TrimPrefix(name, "i18n/"+i18n.DefaultLang+"."), ".json")
		cat, err := i18n.LoadFor(FS, i18n.DefaultLang, goos)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for key, text := range cat {
			if text == base[key] {
				continue
			}
			if strings.ContainsAny(allowed.ReplaceAllString(text, ""), "<>") {
				t.Errorf("%s: text %q contains markup: %q", name, key, text)
			}
		}
	}
}

// TestTextMarkup keeps markup out of the texts except the few inline spans
// that data-i18n-html sets.
func TestTextMarkup(t *testing.T) {
	cat, err := i18n.Load(FS, i18n.DefaultLang)
	if err != nil {
		t.Fatal(err)
	}
	allowed := regexp.MustCompile(`</?span(?: class="mono")?>`)
	for key, text := range cat {
		if strings.ContainsAny(allowed.ReplaceAllString(text, ""), "<>") {
			t.Errorf("text %q contains markup: %q", key, text)
		}
	}
}
