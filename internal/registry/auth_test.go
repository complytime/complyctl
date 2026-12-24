// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"oras.land/oras-go/v2/registry/remote/auth"
)

// isolateAuthEnv points every credential location at empty temp
// directories so the developer's real Docker and Podman logins are never read.
func isolateAuthEnv(t *testing.T) (dockerDir, configHome string) {
	t.Helper()
	dockerDir = t.TempDir()
	configHome = t.TempDir()
	t.Setenv("DOCKER_CONFIG", dockerDir)
	t.Setenv("REGISTRY_AUTH_FILE", "")
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", configHome)
	return dockerDir, configHome
}

func writeAuthFile(t *testing.T, path, registry, user, pass string) {
	t.Helper()
	token := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
	content := fmt.Sprintf(`{"auths":{%q:{"auth":%q}}}`, registry, token)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestNewCredentialFunc_PodmanAuthFileUsedWhenDockerHasNone(t *testing.T) {
	_, configHome := isolateAuthEnv(t)
	writeAuthFile(t, filepath.Join(configHome, "containers", "auth.json"),
		"ghcr.io", "podman-user", "podman-pass")

	credFunc, err := NewCredentialFunc()
	require.NoError(t, err)

	cred, err := credFunc(context.Background(), "ghcr.io")
	require.NoError(t, err)
	assert.Equal(t, "podman-user", cred.Username)
	assert.Equal(t, "podman-pass", cred.Password)
}

func TestNewCredentialFunc_DockerConfigTakesPrecedence(t *testing.T) {
	dockerDir, configHome := isolateAuthEnv(t)
	writeAuthFile(t, filepath.Join(dockerDir, "config.json"),
		"ghcr.io", "docker-user", "docker-pass")
	writeAuthFile(t, filepath.Join(configHome, "containers", "auth.json"),
		"ghcr.io", "podman-user", "podman-pass")

	credFunc, err := NewCredentialFunc()
	require.NoError(t, err)

	cred, err := credFunc(context.Background(), "ghcr.io")
	require.NoError(t, err)
	assert.Equal(t, "docker-user", cred.Username)
	assert.Equal(t, "docker-pass", cred.Password)
}

func TestNewCredentialFunc_RegistryAuthFileHonored(t *testing.T) {
	isolateAuthEnv(t)
	authFile := filepath.Join(t.TempDir(), "custom-auth.json")
	writeAuthFile(t, authFile, "quay.io", "custom-user", "custom-pass")
	t.Setenv("REGISTRY_AUTH_FILE", authFile)

	credFunc, err := NewCredentialFunc()
	require.NoError(t, err)

	cred, err := credFunc(context.Background(), "quay.io")
	require.NoError(t, err)
	assert.Equal(t, "custom-user", cred.Username)
	assert.Equal(t, "custom-pass", cred.Password)
}

func TestNewCredentialFunc_NoCredentialsReturnsEmpty(t *testing.T) {
	isolateAuthEnv(t)

	credFunc, err := NewCredentialFunc()
	require.NoError(t, err)

	cred, err := credFunc(context.Background(), "ghcr.io")
	require.NoError(t, err)
	assert.Equal(t, auth.EmptyCredential, cred)
}

func TestNewCredentialFunc_MalformedAuthFileReturnsError(t *testing.T) {
	_, configHome := isolateAuthEnv(t)
	authFile := filepath.Join(configHome, "containers", "auth.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(authFile), 0o755))
	require.NoError(t, os.WriteFile(authFile, []byte("{not json"), 0o600))

	_, err := NewCredentialFunc()
	require.Error(t, err)
	assert.Contains(t, err.Error(), authFile)
}

func TestContainersAuthPaths_PodmanLookupOrder(t *testing.T) {
	runtimeDir := t.TempDir()
	configHome := t.TempDir()
	authFile := filepath.Join(t.TempDir(), "auth.json")
	t.Setenv("REGISTRY_AUTH_FILE", authFile)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("XDG_CONFIG_HOME", configHome)

	assert.Equal(t, []string{
		authFile,
		filepath.Join(runtimeDir, "containers", "auth.json"),
		filepath.Join(configHome, "containers", "auth.json"),
	}, containersAuthPaths())
}

func TestContainersAuthPaths_SkipsDuplicates(t *testing.T) {
	configHome := t.TempDir()
	defaultPath := filepath.Join(configHome, "containers", "auth.json")
	t.Setenv("REGISTRY_AUTH_FILE", defaultPath)
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", configHome)

	assert.Equal(t, []string{defaultPath}, containersAuthPaths())
}
