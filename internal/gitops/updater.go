package gitops

import (
	"fmt"
	"sync"

	"github.com/The-EpaG/Lugo/internal/manifest"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

func CheckForUpdates(pluginManifests []manifest.PluginManifest) ([]manifest.PluginManifest, []error) {
	var wg sync.WaitGroup
	var upgradablePlugins []manifest.PluginManifest
	var errors []error
	var mu sync.Mutex

	for _, plugin := range pluginManifests {
		wg.Add(1)
		go func(pluginManifest *manifest.PluginManifest) {
			defer wg.Done()

			newManifest, err := checkForUpdate(pluginManifest)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				errors = append(errors, fmt.Errorf("error checking for updates for %s: %v", pluginManifest.Name, err))
				return
			}
			if newManifest.IsUpgradable() {
				upgradablePlugins = append(upgradablePlugins, *newManifest)
			}
		}(&plugin)
	}

	wg.Wait()

	return upgradablePlugins, errors
}

func checkForUpdate(pluginManifest *manifest.PluginManifest) (*manifest.PluginManifest, error) {
	r, err := git.PlainOpen(*pluginManifest.Path)
	if err != nil {
		return nil, fmt.Errorf("error opening local repository at %q: %w", *pluginManifest.Path, err)
	}

	ref, err := r.Head()
	if err != nil {
		return nil, fmt.Errorf("error getting local HEAD: %w", err)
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

	err = remote.Fetch(&git.FetchOptions{
		Auth: auth,
	})
	if err != nil && err != git.NoErrAlreadyUpToDate {
		return nil, fmt.Errorf("error fetching from remote: %w", err)
	}

	remoteRefs, err := remote.List(&git.ListOptions{
		Auth: auth,
	})
	if err != nil {
		return nil, fmt.Errorf("error listing remote refs: %w", err)
	}

	var remoteHead plumbing.Hash
	for _, remoteRef := range remoteRefs {
		if remoteRef.Name() == ref.Name() {
			remoteHead = remoteRef.Hash()
			break
		}
	}

	if remoteHead.IsZero() {
		return nil, fmt.Errorf("could not find a matching remote reference for %s", ref.Name().String())
	}

	data, err := GetFileContentFromCommit(*pluginManifest.Path, remoteHead.String(), manifest.MANIFEST_FILE_NAME)
	if err != nil {
		return nil, fmt.Errorf("error getting content of manifest.json file from remote: %w", err)
	}

	newManifest, err := manifest.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("error parsing remote manifest.json: %w", err)
	}
	if err := newManifest.Validate(); err != nil {
		return nil, fmt.Errorf("invalid remote manifest.json: %w", err)
	}

	pluginManifest.NewVersion = newManifest.Version
	pluginManifest.RemoteManifest = newManifest

	return pluginManifest, nil
}

func UpgradePlugins(pluginManifests []manifest.PluginManifest) ([]manifest.PluginManifest, []error) {
	var wg sync.WaitGroup
	var upgradedPlugins []manifest.PluginManifest
	var errors []error
	var mu sync.Mutex

	for _, plugin := range pluginManifests {
		wg.Add(1)
		go func(pluginManifest *manifest.PluginManifest) {
			defer wg.Done()

			newManifest, err := upgradePlugin(pluginManifest)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				errors = append(errors, fmt.Errorf("error upgrading plugin %s: %v", pluginManifest.Name, err))
				return
			}

			upgradedPlugins = append(upgradedPlugins, *newManifest)
		}(&plugin)
	}

	wg.Wait()

	return upgradedPlugins, errors
}

func upgradePlugin(pluginManifest *manifest.PluginManifest) (*manifest.PluginManifest, error) {
	if !pluginManifest.IsUpgradable() {
		return nil, fmt.Errorf("plugin %q is already up to date", pluginManifest.Name)
	}

	if err := Pull(*pluginManifest.Path); err != nil {
		return nil, fmt.Errorf("error pulling latest changes: %w", err)
	}

	newManifest, err := manifest.Read(*pluginManifest.Path)
	if err != nil {
		return nil, fmt.Errorf("error reading new manifest: %w", err)
	}
	newManifest.Path = pluginManifest.Path

	return newManifest, nil
}
