package version

import (
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
)

// ParseTag parses a git tag as a semver version (with or without leading "v").
// It returns the version without the leading "v", whether it is a prerelease,
// and whether the tag is a valid canonical semver version.
func ParseTag(tag string) (version string, prerelease bool, ok bool) {
	t := strings.TrimSpace(tag)
	if t == "" {
		return "", false, false
	}
	t = strings.TrimPrefix(t, "v")
	v := "v" + t
	if !semver.IsValid(v) || semver.Canonical(v) != v {
		return "", false, false
	}
	return t, semver.Prerelease(v) != "", true
}

func normalize(ver string) (string, error) {
	t, _, ok := ParseTag(ver)
	if !ok {
		return "", fmt.Errorf("invalid semantic version %q", ver)
	}
	return "v" + t, nil
}

// Compare compares two versions (with or without leading "v").
func Compare(a, b string) int {
	na, errA := normalize(a)
	nb, errB := normalize(b)
	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}
	return semver.Compare(na, nb)
}

// IsNewer reports whether candidate is greater than current in semver order.
func IsNewer(candidate, current string) (bool, error) {
	cand, err := normalize(candidate)
	if err != nil {
		return false, err
	}
	cur, err := normalize(current)
	if err != nil {
		return false, fmt.Errorf("installed version %q is not a valid semantic version: %w", current, err)
	}
	return semver.Compare(cand, cur) > 0, nil
}

// LatestTag returns the highest semver tag from the list. Prerelease tags are
// skipped unless includePrerelease is true.
func LatestTag(tags []string, includePrerelease bool) (string, bool) {
	bestTag := ""
	bestVersion := ""
	for _, tag := range tags {
		ver, pre, ok := ParseTag(tag)
		if !ok {
			continue
		}
		if pre && !includePrerelease {
			continue
		}
		if bestTag == "" || semver.Compare("v"+ver, "v"+bestVersion) > 0 {
			bestTag = tag
			bestVersion = ver
		}
	}
	if bestTag == "" {
		return "", false
	}
	return bestTag, true
}

// ResolveTag finds the tag matching the requested version. The exact tag name
// is matched first; otherwise a tag with the same normalized version (with or
// without the leading "v") is returned.
func ResolveTag(tags []string, requested string) (string, bool) {
	req := strings.TrimSpace(requested)
	for _, tag := range tags {
		if tag == req {
			return tag, true
		}
	}
	reqVersion, _, ok := ParseTag(req)
	if !ok {
		return "", false
	}
	for _, tag := range tags {
		ver, _, ok := ParseTag(tag)
		if ok && ver == reqVersion {
			return tag, true
		}
	}
	return "", false
}

// ManifestVersionMatches reports whether a manifest version corresponds to the
// given tag (ignoring an optional leading "v"). The moving "stable" tag accepts
// any stable semver manifest version.
func ManifestVersionMatches(tag, manifestVersion string) bool {
	if strings.TrimSpace(tag) == "stable" {
		_, pre, ok := ParseTag(strings.TrimSpace(manifestVersion))
		return ok && !pre
	}

	tagVersion, _, ok := ParseTag(tag)
	if !ok {
		return false
	}
	manifestVer, _, ok := ParseTag(strings.TrimSpace(manifestVersion))
	if !ok {
		return false
	}
	return tagVersion == manifestVer
}
