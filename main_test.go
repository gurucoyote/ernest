package main

import "testing"

// TestStartsREPL pins the rule that keeps machine output parseable: only a bare
// invocation opens the loop.
func TestStartsREPL(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"bare", []string{"ernest"}, true},
		{"one shot", []string{"ernest", "draw", "--json"}, false},
		{"serve", []string{"ernest", "serve"}, false},
	}
	for _, c := range cases {
		if got := startsREPL(c.args); got != c.want {
			t.Errorf("%s: startsREPL(%v) = %v, want %v", c.name, c.args, got, c.want)
		}
	}
}
