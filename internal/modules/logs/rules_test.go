package logs

import (
	"net/url"
	"testing"

	"github.com/amrylil/dockpilot/internal/logtail"
)

func TestParseOptions(t *testing.T) {
	for query, want := range map[string]logtail.Options{
		"":                                   {Filter: "all", Tail: 200, Follow: true},
		"filter=ERROR&q=A+b&tail=5&follow=0": {Filter: "error", Query: "A b", Tail: 5},
		"tail=999999":                        {Filter: "all", Tail: 5000, Follow: true},
	} {
		q, _ := url.ParseQuery(query)
		if got, err := parseOptions(q, 200); err != nil || got != want {
			t.Errorf("parseOptions(%q) = %+v, %v", query, got, err)
		}
	}
	for _, query := range []string{"filter=warn", "tail=0", "tail=x", "follow=maybe"} {
		q, _ := url.ParseQuery(query)
		if _, err := parseOptions(q, 200); err == nil {
			t.Errorf("parseOptions(%q) accepted the query", query)
		}
	}
}

func TestParseBuildLine(t *testing.T) {
	const ts = "2026-12-24T01:02:03.4Z"
	if ev := parseBuildLine("[" + ts + "] Pulling web"); ev.Timestamp != ts || ev.Message != "Pulling web" || ev.Stream != "build" {
		t.Errorf("got %+v", ev)
	}
	for _, line := range []string{"[web] ready", "plain", "[", ""} {
		if ev := parseBuildLine(line); ev.Timestamp != "" || ev.Message != line {
			t.Errorf("parseBuildLine(%q) = %+v", line, ev)
		}
	}
}
