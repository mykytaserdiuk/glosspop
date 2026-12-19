// Package updater finds out whether a newer GlossPop release exists and, on
// macOS, replaces the installed app bundle with it.
//
// It knows nothing about the GUI. The app decides when to check (only when the
// user turned the update check on, see settings.UpdateCheck) and asks before it
// downloads and installs anything.
//
// The release feed is update.json, published with every release (see
// scripts/build-macos-app.sh). Trust rests on HTTPS to the release host, the
// SHA-256 and size from the feed, and checks of the new bundle (identifier,
// version, code signature) before it replaces the old one.
package updater

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Version is a semantic version: MAJOR.MINOR.PATCH with an optional
// pre-release suffix (0.2.0-beta.1).
type Version struct {
	Major, Minor, Patch int
	Pre                 string
}

var versionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)

// ParseVersion reads "1.2.3", "v1.2.3" or "1.2.3-beta.1".
func ParseVersion(s string) (Version, error) {
	m := versionPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Version{}, fmt.Errorf("invalid version %q", s)
	}
	var v Version
	for i, p := range []*int{&v.Major, &v.Minor, &v.Patch} {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return Version{}, fmt.Errorf("invalid version %q: %w", s, err)
		}
		*p = n
	}
	v.Pre = m[4]
	return v, nil
}

// String returns the version without a leading "v".
func (v Version) String() string {
	if v.Pre == "" {
		return v.Core()
	}
	return v.Core() + "-" + v.Pre
}

// Core returns MAJOR.MINOR.PATCH, the form used for CFBundleShortVersionString.
func (v Version) Core() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare returns -1, 0 or +1 when v is older than, equal to or newer than w,
// following semver precedence: 1.0.0-beta < 1.0.0.
func (v Version) Compare(w Version) int {
	for _, d := range []int{v.Major - w.Major, v.Minor - w.Minor, v.Patch - w.Patch} {
		if d != 0 {
			return sign(d)
		}
	}
	switch {
	case v.Pre == w.Pre:
		return 0
	case v.Pre == "":
		return 1
	case w.Pre == "":
		return -1
	}
	return comparePre(strings.Split(v.Pre, "."), strings.Split(w.Pre, "."))
}

// comparePre compares dot-separated pre-release identifiers: numbers
// numerically, numbers before words, words in ASCII order, shorter list first.
func comparePre(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		na, errA := strconv.Atoi(a[i])
		nb, errB := strconv.Atoi(b[i])
		switch {
		case errA == nil && errB == nil:
			if na != nb {
				return sign(na - nb)
			}
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
	}
	return sign(len(a) - len(b))
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
