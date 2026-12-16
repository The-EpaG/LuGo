package cmd

import (
	"strings"
	"testing"
)

func TestSelectInstallTag(t *testing.T) {
	tags := []string{"v1.0.0", "v1.1.0", "v1.2.0-rc.1", "stable"}

	tests := []struct {
		name    string
		request string
		pre     bool
		want    string
		wantErr string
	}{
		{name: "default stable", request: "", pre: false, want: "v1.1.0"},
		{name: "default pre", request: "", pre: true, want: "v1.2.0-rc.1"},
		{name: "stable alias ignores prerelease", request: "stable", pre: true, want: "v1.1.0"},
		{name: "version without v", request: "1.0.0", want: "v1.0.0"},
		{name: "version with v", request: "v1.0.0", want: "v1.0.0"},
		{name: "prerelease exact", request: "1.2.0-rc.1", want: "v1.2.0-rc.1"},
		{name: "missing", request: "9.9.9", wantErr: `tag "9.9.9" not found`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectInstallTag(tags, tt.request, tt.pre)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}

	if _, err := selectInstallTag([]string{"v1.0.0-rc.1", "stable"}, "stable", false); err == nil {
		t.Fatal("expected error when only prereleases exist")
	}
}
