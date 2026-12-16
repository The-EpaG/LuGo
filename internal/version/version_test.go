package version

import "testing"

func TestParseTag(t *testing.T) {
	tests := []struct {
		tag        string
		version    string
		prerelease bool
		ok         bool
	}{
		{"v1.2.3", "1.2.3", false, true},
		{"1.2.3", "1.2.3", false, true},
		{"v1.2.3-rc.1", "1.2.3-rc.1", true, true},
		{"v1.2", "", false, false},
		{"release-1", "", false, false},
		{"", "", false, false},
	}
	for _, tt := range tests {
		ver, pre, ok := ParseTag(tt.tag)
		if ok != tt.ok || ver != tt.version || pre != tt.prerelease {
			t.Errorf("ParseTag(%q) = (%q, %v, %v), want (%q, %v, %v)", tt.tag, ver, pre, ok, tt.version, tt.prerelease, tt.ok)
		}
	}
}

func TestIsNewer(t *testing.T) {
	newer, err := IsNewer("1.2.0", "1.1.9")
	if err != nil || !newer {
		t.Fatalf("expected 1.2.0 > 1.1.9, got %v err=%v", newer, err)
	}
	newer, err = IsNewer("v1.2.0-rc.1", "1.2.0")
	if err != nil || newer {
		t.Fatalf("prerelease should be older than release, got %v err=%v", newer, err)
	}
	newer, err = IsNewer("1.0.0", "1.0.0")
	if err != nil || newer {
		t.Fatalf("equal versions should not be newer, got %v err=%v", newer, err)
	}
	if _, err := IsNewer("1.0.0", "not-a-version"); err == nil {
		t.Fatal("expected invalid current version error")
	}
}

func TestLatestTag(t *testing.T) {
	tags := []string{"v1.0.0", "v1.2.0", "v1.3.0-rc.1", "not-semver", "v0.9.0"}

	latest, ok := LatestTag(tags, false)
	if !ok || latest != "v1.2.0" {
		t.Fatalf("expected v1.2.0 stable, got %q (ok=%v)", latest, ok)
	}
	latest, ok = LatestTag(tags, true)
	if !ok || latest != "v1.3.0-rc.1" {
		t.Fatalf("expected v1.3.0-rc.1 with prereleases, got %q (ok=%v)", latest, ok)
	}
	if _, ok := LatestTag([]string{"not-semver", "v1.0.0-rc.1"}, false); ok {
		t.Fatal("expected no stable tag")
	}
	if _, ok := LatestTag(nil, true); ok {
		t.Fatal("expected no tag from empty list")
	}
}

func TestResolveTag(t *testing.T) {
	tags := []string{"v1.0.0", "v1.2.0", "v1.2.0-rc.1"}

	for _, req := range []string{"v1.2.0", "1.2.0"} {
		tag, ok := ResolveTag(tags, req)
		if !ok || tag != "v1.2.0" {
			t.Fatalf("ResolveTag(%q) = %q (ok=%v), want v1.2.0", req, tag, ok)
		}
	}
	if tag, ok := ResolveTag(tags, "v1.2.0-rc.1"); !ok || tag != "v1.2.0-rc.1" {
		t.Fatalf("expected exact prerelease tag, got %q (ok=%v)", tag, ok)
	}
	if _, ok := ResolveTag(tags, "2.0.0"); ok {
		t.Fatal("expected missing version not to resolve")
	}
}

func TestManifestVersionMatches(t *testing.T) {
	if !ManifestVersionMatches("v1.2.3", "1.2.3") {
		t.Fatal("expected match")
	}
	if !ManifestVersionMatches("1.2.3", "v1.2.3") {
		t.Fatal("expected match ignoring leading v")
	}
	if ManifestVersionMatches("v1.2.3", "1.2.4") {
		t.Fatal("expected mismatch")
	}
	if ManifestVersionMatches("not-semver", "not-semver") {
		t.Fatal("expected invalid tag to fail")
	}
}
