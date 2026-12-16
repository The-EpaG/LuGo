package gitops

import "testing"

func TestIsSSHURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"ssh://git@example.com/repo.git", true},
		{"git@example.com:user/repo.git", true},
		{"https://example.com/repo.git", false},
		{"http://example.com/repo.git", false},
		{"file:///tmp/repo", false},
		{"/tmp/repo", false},
	}

	for _, tt := range tests {
		if got := isSSHURL(tt.url); got != tt.want {
			t.Errorf("isSSHURL(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestAuthForURLNonSSHIsAnonymous(t *testing.T) {
	for _, url := range []string{"https://example.com/repo.git", "file:///tmp/repo", "/tmp/repo"} {
		auth, err := authForURL(url)
		if err != nil {
			t.Fatalf("authForURL(%q) returned error: %v", url, err)
		}
		if auth != nil {
			t.Fatalf("authForURL(%q) expected nil auth, got %v", url, auth)
		}
	}
}

func TestCandidateRefs(t *testing.T) {
	branchRefs := candidateRefs("main")
	if len(branchRefs) != 2 || branchRefs[0].String() != "refs/heads/main" || branchRefs[1].String() != "refs/tags/main" {
		t.Fatalf("unexpected candidateRefs(main): %v", branchRefs)
	}

	fullRefs := candidateRefs("refs/tags/v1.0.0")
	if len(fullRefs) != 1 || fullRefs[0].String() != "refs/tags/v1.0.0" {
		t.Fatalf("unexpected candidateRefs(full): %v", fullRefs)
	}

	defaultRefs := candidateRefs("")
	if len(defaultRefs) != 1 || defaultRefs[0] != "" {
		t.Fatalf("unexpected candidateRefs(empty): %v", defaultRefs)
	}
}
