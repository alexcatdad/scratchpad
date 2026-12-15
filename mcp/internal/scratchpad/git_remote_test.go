package scratchpad

import "testing"

func TestRemoteComparisonUsesTransportDefaults(t *testing.T) {
	for remote, want := range map[string]string{
		"git@example.test:org/repo.git":                 "example.test/org/repo",
		"ssh://git@EXAMPLE.test:00022/org/repo.git":     "example.test/org/repo",
		"git://example.test:09418/org/repo.git":         "example.test/org/repo",
		"https://example.test:00443/org/repo.git":       "example.test/org/repo",
		"http://example.test:00080/org/repo.git":        "example.test/org/repo",
		"ssh://git@example.test:00443/org/repo.git":     "example.test:443/org/repo",
		"ssh://git@[::1]:22/org/repo.git":               "[::1]/org/repo",
		"ssh://git@[::1]:2222/org/repo.git":             "[::1]:2222/org/repo",
		"https://example.test/org/old/../a%23b%3Fc.git": "example.test/org/a%23b%3Fc",
	} {
		if got, err := NormalizeRemote(remote); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", remote, got, err, want)
		}
	}
	for _, remote := range []string{"ssh://example.test/a%2Fb", "https://example.test/a%5Cb", "file:///local/repo"} {
		if _, err := NormalizeRemote(remote); err == nil {
			t.Errorf("accepted invalid remote %s", remote)
		}
	}
}

func TestDiscoverPreservesSanitizedOriginWhenAliasesAgree(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init")
	run(t, dir, "remote", "add", "origin", "ssh://git@example.test:00022/org/a%23b.git?discard#fragment")
	run(t, dir, "remote", "set-url", "--add", "origin", "git@example.test:org/a%23b.git")
	run(t, dir, "remote", "add", "upstream", "https://user@example.test/org/a%23b.git")
	g, err := Discover(t.Context(), dir)
	if err != nil || g.Remote != "ssh://example.test:00022/org/a%23b.git" || g.RepositoryIdentity != "example.test/org/a%23b" {
		t.Fatalf("unexpected discovery: %+v, %v", g, err)
	}
	run(t, dir, "remote", "set-url", "--add", "origin", "ssh://git@example.test:443/org/a%23b.git")
	g, err = Discover(t.Context(), dir)
	if err == nil || g.Remote != "" || g.RepositoryIdentity != "" {
		t.Fatalf("conflicting SSH port must force explicit selection: %+v, %v", g, err)
	}
}
