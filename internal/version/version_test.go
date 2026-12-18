package version

import "testing"

func TestParseMajor(t *testing.T) {
	tests := []struct {
		input string
		major int
		ok    bool
	}{
		{"v2.0.0", 2, true},
		{"2.1.4", 2, true},
		{"V1.0.0", 1, true},
		{"v10.2.3-beta.1+exp", 10, true},
		{"0.5.0", 0, true},
		{"dev", 0, false},
		{"", 0, false},
		{"v", 0, false},
		{"vX.0.0", 0, false},
	}

	for _, tc := range tests {
		got, ok := ParseMajor(tc.input)
		if got != tc.major || ok != tc.ok {
			t.Errorf("ParseMajor(%q) = (%d, %v), want (%d, %v)", tc.input, got, ok, tc.major, tc.ok)
		}
	}
}

func TestCompatibleMajor(t *testing.T) {
	tests := []struct {
		server string
		agent  string
		want   bool
	}{
		{"v2.0.0", "v2.0.0", true},
		{"v2.0.0", "v2.4.1", true},
		{"v2.1.0", "v1.0.0", false},
		{"v1.9.9", "v2.0.0", false},
		{"dev", "v2.0.0", true},
		{"v2.0.0", "dev", true},
		{"dev", "dev", true},
		{"", "v2.0.0", true},
	}

	for _, tc := range tests {
		if got := CompatibleMajor(tc.server, tc.agent); got != tc.want {
			t.Errorf("CompatibleMajor(%q, %q) = %v, want %v", tc.server, tc.agent, got, tc.want)
		}
	}
}
