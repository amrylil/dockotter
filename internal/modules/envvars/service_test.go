package envvars

import "testing"

func TestNormalize(t *testing.T) {
	vars := []Var{{Key: " APP_KEY "}, {Key: "_x1"}}
	if err := normalize(vars); err != nil || vars[0].Key != "APP_KEY" {
		t.Fatalf("normalize = %+v, %v", vars, err)
	}
	for message, vars := range map[string][]Var{
		"invalid environment variable key: 1A":   {{Key: "1A"}},
		"invalid environment variable key: A-B":  {{Key: "A-B"}},
		"invalid environment variable key: ":     {{Key: ""}},
		"duplicate environment variable key: AB": {{Key: "AB"}, {Key: " AB"}},
	} {
		if err := normalize(vars); err == nil || err.Error() != message {
			t.Errorf("got %v, want %q", err, message)
		}
	}
}
