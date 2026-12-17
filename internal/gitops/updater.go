package gitops

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/The-EpaG/LuGo/internal/manifest"
	"github.com/The-EpaG/LuGo/internal/version"
	"github.com/go-git/go-git/v5"
)

func CheckForUpdates(pluginManifests []manifest.PluginManifest, includePrerelease bool) ([]manifest.PluginManifest, []error) {
	var wg sync.WaitGroup
	var upgradablePlugins []manifest.PluginManifest
	var errors []error
	var mu sync.Mutex

	for i := range pluginManifests {
		pluginManifest := pluginManifests[i]
		wg.Add(1)
		go func() {
			defer wg.Done()

			newManifest, err := checkForUpdate(&pluginManifest, includePrerelease)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				errors = append(errors, fmt.Errorf("error checking for updates for %s: %v", pluginManifest.Name, err))
				return
			}
			if newManifest.IsUpgradable() {
				upgradablePlugins = append(upgradablePlugins, *newManifest)
			}
		}()
	}

	wg.Wait()

	return upgradablePlugins, errors
}

func checkForUpdate(pluginManifest *manifest.PluginManifest, includePrerelease bool) (*manifest.PluginManifest, error) {
	if pluginManifest.Local {
		return nil, fmt.Errorf("local development plugins cannot be updated")
	}

	repoPath := *pluginManifest.Path
	r, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("error opening local repository at %q: %w", repoPath, err)
	}

	remote, err := r.Remote("origin")
	if err != nil {
		return nil, fmt.Errorf("error getting remote 'origin': %w", err)
	}
	remoteURLs := remote.Config().URLs
	if len(remoteURLs) == 0 {
		return nil, fmt.Errorf("remote 'origin' has no URL configured")
	}
	auth, err := authForURL(remoteURLs[0])
	if err != nil {
		return nil, fmt.Errorf("failed to get authentication: %w", err)
	}

	refs, err := remote.List(&git.ListOptions{Auth: auth})
	if err != nil {
		return nil, fmt.Errorf("error listing remote refs: %w", err)
	}

	var tags []string
	for _, ref := range refs {
		name := ref.Name().String()
		if strings.HasPrefix(name, "refs/tags/") && !strings.HasSuffix(name, "^{}") {
			tags = append(tags, strings.TrimPrefix(name, "refs/tags/"))
		}
	}
	if len(tags) == 0 {
		return nil, fmt.Errorf("repository has no tags")
	}

	latestTag, ok := version.LatestTag(tags, includePrerelease)
	if !ok {
		if !includePrerelease {
			return nil, fmt.Errorf("no stable tag found (use --pre to include prereleases)")
		}
		return nil, fmt.Errorf("no valid semver tags found")
	}

	latestVersion, _, _ := version.ParseTag(latestTag)
	newer, err := version.IsNewer(latestVersion, pluginManifest.Version)
	if err != nil {
		return nil, err
	}

	result := *pluginManifest
	result.NewVersion = pluginManifest.Version
	result.NewTag = ""
	result.RemoteManifest = nil
	if !newer {
		return &result, nil
	}

	if err := remote.Fetch(&git.FetchOptions{
		Auth:  auth,
		Force: true,
		Tags:  git.AllTags,
	}); err != nil && err != git.NoErrAlreadyUpToDate {
		return nil, fmt.Errorf("error fetching tags from remote: %w", err)
	}

	commitHash, err := resolveTagCommit(r, latestTag)
	if err != nil {
		return nil, err
	}

	data, err := GetFileContentFromCommit(repoPath, commitHash.String(), manifest.MANIFEST_FILE_NAME)
	if err != nil {
		return nil, fmt.Errorf("error getting remote manifest.json at tag %q: %w", latestTag, err)
	}
	newManifest, err := manifest.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("error parsing remote manifest.json: %w", err)
	}
	if err := newManifest.Validate(); err != nil {
		return nil, fmt.Errorf("invalid remote manifest.json: %w", err)
	}
	if !version.ManifestVersionMatches(latestTag, newManifest.Version) {
		return nil, fmt.Errorf("remote manifest version %q does not match tag %q", newManifest.Version, latestTag)
	}

	result.NewVersion = newManifest.Version
	result.NewTag = latestTag
	result.RemoteManifest = newManifest
	return &result, nil
}

func UpgradePlugins(pluginManifests []manifest.PluginManifest) ([]manifest.PluginManifest, []error) {
	var wg sync.WaitGroup
	var upgradedPlugins []manifest.PluginManifest
	var errors []error
	var mu sync.Mutex

	for i := range pluginManifests {
		pluginManifest := pluginManifests[i]
		wg.Add(1)
		go func() {
			defer wg.Done()

			newManifest, err := upgradePlugin(&pluginManifest)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				errors = append(errors, fmt.Errorf("error upgrading plugin %s: %v", pluginManifest.Name, err))
				return
			}

			upgradedPlugins = append(upgradedPlugins, *newManifest)
		}()
	}

	wg.Wait()

	return upgradedPlugins, errors
}

func upgradePlugin(pluginManifest *manifest.PluginManifest) (*manifest.PluginManifest, error) {
	if !pluginManifest.IsUpgradable() {
		return nil, fmt.Errorf("plugin %q is already up to date", pluginManifest.Name)
	}
	if pluginManifest.NewTag == "" {
		return nil, fmt.Errorf("plugin %q has no target tag", pluginManifest.Name)
	}
	if pluginManifest.Local {
		return nil, fmt.Errorf("local development plugins cannot be upgraded")
	}

	pluginPath := *pluginManifest.Path
	backupDir, err := backupPluginDir(pluginPath)
	if err != nil {
		return nil, fmt.Errorf("could not create backup: %w", err)
	}

	if err := CheckoutTag(pluginPath, pluginManifest.NewTag); err != nil {
		if restoreErr := restorePluginDir(pluginPath, backupDir); restoreErr != nil {
			return nil, fmt.Errorf("%w (rollback failed: %v)", err, restoreErr)
		}
		return nil, err
	}

	newManifest, err := manifest.Read(pluginPath)
	if err != nil {
		if restoreErr := restorePluginDir(pluginPath, backupDir); restoreErr != nil {
			return nil, fmt.Errorf("error reading new manifest: %w (rollback failed: %v)", err, restoreErr)
		}
		return nil, fmt.Errorf("error reading new manifest: %w", err)
	}
	if !version.ManifestVersionMatches(pluginManifest.NewTag, newManifest.Version) {
		mismatchErr := fmt.Errorf("manifest version %q does not match tag %q", newManifest.Version, pluginManifest.NewTag)
		if restoreErr := restorePluginDir(pluginPath, backupDir); restoreErr != nil {
			return nil, fmt.Errorf("%w (rollback failed: %v)", mismatchErr, restoreErr)
		}
		return nil, mismatchErr
	}

	_ = os.RemoveAll(backupDir)
	newManifest.Path = pluginManifest.Path
	return newManifest, nil
}

func backupPluginDir(pluginPath string) (string, error) {
	backupDir, err := os.MkdirTemp(filepath.Dir(pluginPath), ".lugo-backup-*")
	if err != nil {
		return "", err
	}
	if err := copyDirContents(pluginPath, backupDir); err != nil {
		os.RemoveAll(backupDir)
		return "", err
	}
	return backupDir, nil
}

func restorePluginDir(pluginPath, backupDir string) error {
	if err := os.RemoveAll(pluginPath); err != nil {
		return err
	}
	return os.Rename(backupDir, pluginPath)
}

func copyDirContents(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(srcPath)
			if err != nil {
				return err
			}
			if err := os.Symlink(target, dstPath); err != nil {
				return err
			}
			continue
		}
		if entry.IsDir() {
			if err := os.MkdirAll(dstPath, info.Mode().Perm()); err != nil {
				return err
			}
			if err := copyDirContents(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(srcPath, dstPath, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
