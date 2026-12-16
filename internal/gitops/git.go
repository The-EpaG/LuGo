package gitops

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

var scpLikeURL = regexp.MustCompile(`^[^/@:]+@[^/:]+:.+$`)

func isSSHURL(repoURL string) bool {
	return strings.HasPrefix(repoURL, "ssh://") || scpLikeURL.MatchString(repoURL)
}

func getSshAuth() (*ssh.AuthMethod, error) {
	auth, err := ssh.DefaultAuthBuilder("git")
	if err != nil {
		return nil, fmt.Errorf("failed to create default SSH auth builder: %w. Ensure your SSH agent is running or your private keys (e.g., id_rsa, id_ed25519) are in ~/.ssh/", err)
	}

	if auth == nil {
		return nil, fmt.Errorf("ssh authentication failed: no credentials found. Ensure your SSH agent is running or your private keys (e.g., id_rsa, id_ed25519) are in ~/.ssh/")
	}

	return &auth, nil
}

// authForURL returns SSH authentication only for SSH URLs; other transports stay anonymous.
func authForURL(repoURL string) (transport.AuthMethod, error) {
	if !isSSHURL(repoURL) {
		return nil, nil
	}

	auth, err := getSshAuth()
	if err != nil {
		return nil, err
	}

	return *auth, nil
}

func candidateRefs(ref string) []plumbing.ReferenceName {
	if ref == "" {
		return []plumbing.ReferenceName{""}
	}
	if strings.HasPrefix(ref, "refs/") {
		return []plumbing.ReferenceName{plumbing.ReferenceName(ref)}
	}
	return []plumbing.ReferenceName{
		plumbing.NewBranchReferenceName(ref),
		plumbing.NewTagReferenceName(ref),
	}
}

func Clone(repoURL, ref, parentDir string) (string, error) {
	tempDirNamePattern := strings.TrimSuffix(filepath.Base(repoURL), ".git")

	auth, err := authForURL(repoURL)
	if err != nil {
		return "", fmt.Errorf("failed to get authentication: %w", err)
	}

	var lastErr error
	for _, referenceName := range candidateRefs(ref) {
		tempPluginPath, err := os.MkdirTemp(parentDir, ".lugo-tmp-"+tempDirNamePattern+"-*")
		if err != nil {
			return "", fmt.Errorf("could not create temporary directory: %w", err)
		}

		cloneOptions := &git.CloneOptions{
			Auth:  auth,
			URL:   repoURL,
			Depth: 1,
		}
		if referenceName == "" {
			cloneOptions.SingleBranch = true
		} else {
			cloneOptions.ReferenceName = referenceName
		}

		_, err = git.PlainClone(tempPluginPath, false, cloneOptions)
		if err == nil {
			return tempPluginPath, nil
		}

		os.RemoveAll(tempPluginPath)
		lastErr = err
	}

	return "", fmt.Errorf("failed to clone repository: %w", lastErr)
}

func Pull(path string) error {
	r, err := git.PlainOpen(path)
	if err != nil {
		return fmt.Errorf("error opening repository at %q: %w", path, err)
	}

	w, err := r.Worktree()
	if err != nil {
		return fmt.Errorf("error getting worktree: %w", err)
	}

	ref, err := r.Head()
	if err != nil {
		return fmt.Errorf("error getting HEAD: %w", err)
	}

	remote, err := r.Remote("origin")
	if err != nil {
		return fmt.Errorf("error getting remote 'origin': %w", err)
	}

	remoteURLs := remote.Config().URLs
	if len(remoteURLs) == 0 {
		return fmt.Errorf("remote 'origin' has no URL configured")
	}

	auth, err := authForURL(remoteURLs[0])
	if err != nil {
		return fmt.Errorf("failed to get authentication: %w", err)
	}

	err = w.Pull(&git.PullOptions{
		RemoteName:        "origin",
		ReferenceName:     ref.Name(),
		SingleBranch:      true,
		Force:             true,
		RecurseSubmodules: git.NoRecurseSubmodules,
		Auth:              auth,
		Progress:          os.Stdout,
	})

	if err != nil && err != git.NoErrAlreadyUpToDate {
		return fmt.Errorf("error during pull: %w", err)
	}

	return nil
}
