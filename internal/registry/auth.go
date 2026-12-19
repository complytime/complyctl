// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"fmt"
	"os"
	"path/filepath"

	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/credentials"
)

// NewCredentialFunc returns an auth.CredentialFunc backed by the Docker
// credential resolution chain (credHelpers -> credsStore -> auths).
//
// When the Docker config has no credential for a registry, the
// containers-auth.json files written by Podman, Buildah and Skopeo are
// checked next, so a plain `podman login` is enough.
func NewCredentialFunc() (auth.CredentialFunc, error) {
	primary, err := credentials.NewStoreFromDocker(credentials.StoreOptions{})
	if err != nil {
		return nil, err
	}

	var fallbacks []credentials.Store
	for _, path := range containersAuthPaths() {
		store, err := credentials.NewStore(path, credentials.StoreOptions{})
		if err != nil {
			return nil, fmt.Errorf("loading registry auth file %s: %w", path, err)
		}
		fallbacks = append(fallbacks, store)
	}

	return credentials.Credential(credentials.NewStoreWithFallbacks(primary, fallbacks...)), nil
}

// containersAuthPaths lists the containers-auth.json(5) locations in the
// order Podman reads them: $REGISTRY_AUTH_FILE, then
// $XDG_RUNTIME_DIR/containers/auth.json (the Linux default), then
// $XDG_CONFIG_HOME/containers/auth.json, which defaults to
// ~/.config/containers/auth.json (the macOS and Windows default).
// Files that do not exist are harmless: they load as empty stores.
func containersAuthPaths() []string {
	var paths []string
	seen := make(map[string]bool)
	add := func(path string) {
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		if seen[path] {
			return
		}
		seen[path] = true
		paths = append(paths, path)
	}

	add(os.Getenv("REGISTRY_AUTH_FILE"))
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		add(filepath.Join(dir, "containers", "auth.json"))
	}
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			configDir = filepath.Join(home, ".config")
		}
	}
	if configDir != "" {
		add(filepath.Join(configDir, "containers", "auth.json"))
	}
	return paths
}
