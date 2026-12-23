package files

import (
	"strings"
	"testing"
)

func TestCheckName(t *testing.T) {
	for _, name := range []string{"app", ".hidden", "my app", "..."} {
		if err := checkName(name); err != nil {
			t.Errorf("checkName(%q) = %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, "/etc", "a\x00b", strings.Repeat("a", 129)} {
		if checkName(name) == nil {
			t.Errorf("checkName(%q) accepted the name", name)
		}
	}
}
