package testutil

import "testing"

func TestDBName(t *testing.T) {
	cases := []struct{ prefix, name, want string }{
		{"", "game", "rf_test_game"},
		{"claude", "game", "claude_game"},
		{"codex", "migrations", "codex_migrations"},
	}
	for _, c := range cases {
		got, err := dbName(c.prefix, c.name)
		if err != nil || got != c.want {
			t.Fatalf("dbName(%q,%q) = %q, %v; want %q", c.prefix, c.name, got, err, c.want)
		}
	}
	for _, bad := range []string{"Claude", "a-b", "1abc", "a b", "a;b", "averyveryveryveryverylongprefix"} {
		if _, err := dbName(bad, "game"); err == nil {
			t.Fatalf("prefix %q must be rejected", bad)
		}
	}
}
