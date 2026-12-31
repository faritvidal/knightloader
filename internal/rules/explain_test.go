package rules

import "testing"

func TestADryRunExpandsTheBareSpelling(t *testing.T) {
	rep := Preview(Set{Rules: []Rule{{
		Name:   "rename",
		Action: Action{PackageName: "<packagename> (<hoster>)", Filename: "<orgfilenamewithoutext>-<source:1>.<orgfiletype>"},
	}}}, []Candidate{testCandidate()})
	if len(rep.Problems) != 0 {
		t.Fatalf("problems = %v", rep.Problems)
	}
	got := rep.Links[0].Result
	if want := "The Show (example.org)"; got.Package != want {
		t.Errorf("package = %q, want %q", got.Package, want)
	}
	if want := "The.Show.S01E02.1080p-tv.mkv"; got.Filename != want {
		t.Errorf("file name = %q, want %q", got.Filename, want)
	}
}

// Somebody trying a rule out often has a link and no file name beside it.
func TestADryRunReadsTheFileNameOutOfTheLink(t *testing.T) {
	set := Set{Rules: []Rule{{
		Name:       "no recovery volumes",
		Conditions: []Condition{{Field: FieldFiletype, Op: OpEquals, Value: "rev"}},
		Action:     Action{Comment: "matched"},
	}}}
	for link, want := range map[string]string{
		"https://host.example/f/abc/Show.part1.rev":        "Show.part1.rev",
		"https://host.example/f/abc/Show.part1.rev.html":   "Show.part1.rev",
		"https://host.example/f/abc/The%20Show.rev?dl=1":   "The Show.rev",
		"https://host.example/f/abc/index.html":            "index.html",
		"https://host.example/f/abc":                       "",
		"https://host.example":                             "",
		"magnet:?xt=urn:btih:0123456789012345678901234567": "",
	} {
		got := Preview(set, []Candidate{{URL: link}}).Links[0]
		if got.Filename != want {
			t.Errorf("%s: file name = %q, want %q", link, got.Filename, want)
		}
		if fits := len(got.Matched) == 1; fits != (len(want) > 4 && want[len(want)-4:] == ".rev") {
			t.Errorf("%s: matched = %v", link, got.Matched)
		}
	}
	got := Preview(set, []Candidate{{URL: "https://host.example/a.rev", Filename: "a.rar"}}).Links[0]
	if got.Filename != "a.rar" || len(got.Matched) != 0 {
		t.Errorf("file name = %q, matched = %v, want the name that was entered to count", got.Filename, got.Matched)
	}
}
