package version

import "testing"

func TestCompare(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want int
		ok   bool
	}{
		{"equal", "0.129.0", "0.129.0", 0, true},
		{"v prefix is the same release", "v0.129.0", "0.129.0", 0, true},
		{"patch older", "0.128.2", "0.129.0", -1, true},
		{"minor newer", "0.130.0", "0.129.9", 1, true},
		{"numeric not lexical", "0.10.0", "0.9.0", 1, true},
		{"major newer", "1.0.0", "0.999.0", 1, true},
		{"brew revision is the same release", "0.128.1_1", "0.128.1", 0, true},
		{"pre-release before release", "0.130.0-rc.1", "0.130.0", -1, true},
		{"pre-releases by label", "0.130.0-rc.2", "0.130.0-rc.1", 1, true},
		{"describe build after its tag", "v0.124.0-3-g73d4980f", "0.124.0", 1, true},
		{"describe builds by commit count", "v0.124.0-3-g73d4980f", "v0.124.0-4-g09542132", -1, true},
		{"describe build before the next release", "v0.124.0-3-g73d4980f", "0.125.0", -1, true},
		{"snapshot after its tag", "v0.129.0-next", "0.129.0", 1, true},
		{"two-part version", "1.2", "1.2.0", 0, true},
		{"dev is unknown", "dev", "0.129.0", 0, false},
		{"devel is unknown", "0.129.0", "(devel)", 0, false},
		{"empty is unknown", "", "0.129.0", 0, false},
		{"garbage suffix is unknown", "0.129.0x", "0.129.0", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Compare(tt.a, tt.b)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("Compare(%q, %q) = %d, %v; want %d, %v", tt.a, tt.b, got, ok, tt.want, tt.ok)
			}
			if !ok {
				return
			}
			if back, _ := Compare(tt.b, tt.a); back != -tt.want {
				t.Fatalf("Compare(%q, %q) = %d, not the reverse of %d", tt.b, tt.a, back, tt.want)
			}
		})
	}
}
