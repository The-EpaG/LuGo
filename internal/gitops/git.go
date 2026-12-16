package gitops

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/go-git/go-git/v5/storage/memory"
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

// ListRemoteTags returns the sorted tag names available on the remote repository.
func ListRemoteTags(repoURL string) ([]string, error) {
	auth, err := authForURL(repoURL)
	if err != nil {
		return nil, fmt.Errorf("failed to get authentication: %w", err)
	}

	remote := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{
		Name: "origin",
		URLs: []string{repoURL},
	})
	refs, err := remote.List(&git.ListOptions{Auth: auth})
	if err != nil {
		return nil, fmt.Errorf("failed to list remote refs: %w", err)
	}

	var tags []string
	for _, ref := range refs {
		name := ref.Name().String()
		if strings.HasPrefix(name, "refs/tags/") && !strings.HasSuffix(name, "^{}") {
			tags = append(tags, strings.TrimPrefix(name, "refs/tags/"))
		}
	}
	sort.Strings(tags)
	return tags, nil
}

// CloneTag clones a repository at exactly the given tag.
func CloneTag(repoURL, tag, parentDir string) (string, error) {
	if strings.TrimSpace(tag) == "" {
		return "", fmt.Errorf("a tag is required")
	}

	auth, err := authForURL(repoURL)
	if err != nil {
		return "", fmt.Errorf("failed to get authentication: %w", err)
	}

	tempDirNamePattern := strings.TrimSuffix(filepath.Base(repoURL), ".git")
	tempPluginPath, err := os.MkdirTemp(parentDir, ".lugo-tmp-"+tempDirNamePattern+"-*")
	if err != nil {
		return "", fmt.Errorf("could not create temporary directory: %w", err)
	}

	_, err = git.PlainClone(tempPluginPath, false, &git.CloneOptions{
		Auth:          auth,
		URL:           repoURL,
		ReferenceName: plumbing.NewTagReferenceName(tag),
		Depth:         1,
	})
	if err != nil {
		os.RemoveAll(tempPluginPath)
		return "", fmt.Errorf("failed to clone tag %q: %w", tag, err)
	}

	return tempPluginPath, nil
}

// CheckoutTag fetches tags from origin and checks out the given tag in the
// working tree of an existing repository.
func CheckoutTag(repoPath, tag string) error {
	r, err := git.PlainOpen(repoPath)
	if err != nil {
		return fmt.Errorf("error opening repository at %q: %w", repoPath, err)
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

	if err := remote.Fetch(&git.FetchOptions{
		Auth:  auth,
		Force: true,
		Tags:  git.AllTags,
	}); err != nil && err != git.NoErrAlreadyUpToDate {
		return fmt.Errorf("error fetching tags: %w", err)
	}

	commitHash, err := resolveTagCommit(r, tag)
	if err != nil {
		return err
	}

	w, err := r.Worktree()
	if err != nil {
		return fmt.Errorf("error getting worktree: %w", err)
	}
	if err := w.Checkout(&git.CheckoutOptions{Hash: commitHash, Force: true}); err != nil {
		return fmt.Errorf("error checking out tag %q: %w", tag, err)
	}

	return nil
}

func resolveTagCommit(r *git.Repository, tag string) (plumbing.Hash, error) {
	ref, err := r.Tag(tag)
	if err != nil {
		return plumbing.ZeroHash, fmt.Errorf("tag %q not found: %w", tag, err)
	}

	hash := ref.Hash()
	for i := 0; i < 5; i++ {
		tagObj, err := r.TagObject(hash)
		if err == plumbing.ErrObjectNotFound {
			return hash, nil
		}
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("error reading tag %q: %w", tag, err)
		}
		hash = tagObj.Target
	}

	return plumbing.ZeroHash, fmt.Errorf("tag %q is nested too deeply", tag)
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
