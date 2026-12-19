package updater

import "testing"

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in      string
		want    Version
		wantErr bool
	}{
		{in: "0.0.2", want: Version{0, 0, 2, ""}},
		{in: "v1.12.3", want: Version{1, 12, 3, ""}},
		{in: "0.2.0-beta.1", want: Version{0, 2, 0, "beta.1"}},
		{in: " 2.0.0-rc-1 ", want: Version{2, 0, 0, "rc-1"}},
		{in: "", wantErr: true},
		{in: "dev", wantErr: true},
		{in: "1.2", wantErr: true},
		{in: "1.2.3.4", wantErr: true},
		{in: "01.2.3", wantErr: true},
		{in: "1.2.3-", wantErr: true},
		{in: "1.2.3-beta..1", wantErr: true},
		{in: "1.2.3+build", wantErr: true},
	}
	for _, tt := range tests {
		got, err := ParseVersion(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ParseVersion(%q) = %v, want error", tt.in, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("ParseVersion(%q) = %v, %v; want %v", tt.in, got, err, tt.want)
		}
	}
}

func TestVersionCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.0.2", "0.0.2", 0},
		{"0.0.3", "0.0.2", 1},
		{"0.1.0", "0.0.9", 1},
		{"1.0.0", "0.99.99", 1},
		{"0.0.10", "0.0.9", 1},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
		{"1.0.0-beta.2", "1.0.0-beta.11", -1},
		{"1.0.0-beta", "1.0.0-beta.1", -1},
		{"1.0.0-1", "1.0.0-alpha", -1},
		{"1.0.0-beta.1", "1.0.0-beta.1", 0},
	}
	for _, tt := range tests {
		a, b := mustVersion(t, tt.a), mustVersion(t, tt.b)
		if got := a.Compare(b); got != tt.want {
			t.Errorf("%s.Compare(%s) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := b.Compare(a); got != -tt.want {
			t.Errorf("%s.Compare(%s) = %d, want %d", tt.b, tt.a, got, -tt.want)
		}
	}
}

func TestVersionString(t *testing.T) {
	v := mustVersion(t, "v0.2.0-beta.1")
	if v.String() != "0.2.0-beta.1" || v.Core() != "0.2.0" {
		t.Fatalf("String() = %q, Core() = %q", v.String(), v.Core())
	}
}

func mustVersion(t *testing.T, s string) Version {
	t.Helper()
	v, err := ParseVersion(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
