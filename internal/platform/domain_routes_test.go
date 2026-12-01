package platform

import "testing"

func TestDomainRoutes_MatchFirstRuleWins(t *testing.T) {
	table, err := CompileDomainRoutes([]string{
		"api.example.com A",
		".example.com B",
		"*.openai.com C",
		"Chat?.Test.io D",
		"1.2.3.4 E",
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	cases := []struct {
		target string
		want   string
	}{
		{"api.example.com:443", "A"},
		{"API.Example.com.", "A"},
		{"example.com", "B"},
		{"x.y.example.com:8443", "B"},
		{"notexample.com", ""},
		{"api.openai.com", "C"},
		{"openai.com", ""},
		{"chat1.test.io", "D"},
		{"chat12.test.io", ""},
		{"1.2.3.4:80", "E"},
		{"[::1]:80", ""},
		{"", ""},
	}
	for _, tc := range cases {
		got, ok := table.Match(tc.target)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("Match(%q) = %q, %v; want %q", tc.target, got, ok, tc.want)
		}
	}
	if got := table.Targets(); len(got) != 5 {
		t.Fatalf("targets: got %v", got)
	}
}

func TestDomainRoutes_NilTableNeverMatches(t *testing.T) {
	table, err := CompileDomainRoutes(nil)
	if err != nil || table != nil {
		t.Fatalf("empty rules: got %v, %v", table, err)
	}
	if _, ok := table.Match("example.com"); ok {
		t.Fatal("nil table matched")
	}
}

func TestDomainRoutes_RejectsInvalidRules(t *testing.T) {
	for _, rule := range []string{"", "example.com", "a b c", "exa/mple.com A", "example.com bad.name", ". A"} {
		if _, err := CompileDomainRoutes([]string{rule}); err == nil {
			t.Errorf("rule %q: expected error", rule)
		}
	}
}
