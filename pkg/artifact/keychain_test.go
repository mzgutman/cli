// Copyright © 2026 The Tekton Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package artifact

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	crname "github.com/google/go-containerregistry/pkg/name"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

type fakeResource struct {
	registry string
}

func (f fakeResource) RegistryStr() string { return f.registry }
func (f fakeResource) String() string      { return f.registry }

func TestRegistryMatch(t *testing.T) {
	tests := []struct {
		name      string
		configKey string
		registry  string
		want      bool
	}{
		{name: "exact match", configKey: "quay.io", registry: "quay.io", want: true},
		{name: "https URL", configKey: "https://quay.io", registry: "quay.io", want: true},
		{name: "https URL with path", configKey: "https://quay.io/v1/", registry: "quay.io", want: true},
		{name: "https URL with trailing slash", configKey: "https://quay.io/", registry: "quay.io", want: true},
		{name: "docker hub legacy", configKey: "https://index.docker.io/v1/", registry: "index.docker.io", want: true},
		{name: "case insensitive", configKey: "Quay.IO", registry: "quay.io", want: true},
		{name: "no match", configKey: "docker.io", registry: "quay.io", want: false},
		{name: "partial host no match", configKey: "notquay.io", registry: "quay.io", want: false},
		{name: "bare host with trailing slash", configKey: "quay.io/", registry: "quay.io", want: true},
		{name: "http URL", configKey: "http://registry.example.com", registry: "registry.example.com", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := registryMatch(tt.configKey, tt.registry)
			if got != tt.want {
				t.Errorf("registryMatch(%q, %q) = %v, want %v", tt.configKey, tt.registry, got, tt.want)
			}
		})
	}
}

func TestParseDockerSecret_DockerConfigJson(t *testing.T) {
	cfg := dockerConfigJSON{
		Auths: map[string]dockerConfigEntry{
			"quay.io": {Auth: base64.StdEncoding.EncodeToString([]byte("user:pass"))},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "s", Namespace: "ns"},
		Type:       corev1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: data},
	}
	parsed, err := parseDockerSecret(secret)
	if err != nil {
		t.Fatalf("parseDockerSecret() error = %v", err)
	}
	if _, ok := parsed.Auths["quay.io"]; !ok {
		t.Error("expected quay.io entry in parsed auths")
	}
}

func TestParseDockerSecret_Dockercfg(t *testing.T) {
	legacy := map[string]dockerConfigEntry{
		"https://quay.io/v1/": {Auth: base64.StdEncoding.EncodeToString([]byte("user:pass"))},
	}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "s", Namespace: "ns"},
		Type:       corev1.SecretTypeDockercfg,
		Data:       map[string][]byte{corev1.DockerConfigKey: data},
	}
	parsed, err := parseDockerSecret(secret)
	if err != nil {
		t.Fatalf("parseDockerSecret() error = %v", err)
	}
	if _, ok := parsed.Auths["https://quay.io/v1/"]; !ok {
		t.Error("expected https://quay.io/v1/ entry in parsed auths")
	}
}

func TestParseDockerSecret_UnsupportedType(t *testing.T) {
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "s", Namespace: "ns"},
		Type:       corev1.SecretTypeOpaque,
	}
	if _, err := parseDockerSecret(secret); err == nil {
		t.Error("expected error for unsupported secret type")
	}
}

func TestParseDockerSecret_EmptyData(t *testing.T) {
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "s", Namespace: "ns"},
		Type:       corev1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: {}},
	}
	if _, err := parseDockerSecret(secret); err == nil {
		t.Error("expected error for empty data")
	}
}

func TestPullSecretsKeychainResolve(t *testing.T) {
	kc := &pullSecretsKeychain{configs: []dockerConfigJSON{
		{Auths: map[string]dockerConfigEntry{
			"docker.io": {Auth: "ZG9ja2VyOnBhc3M="},
		}},
		{Auths: map[string]dockerConfigEntry{
			"https://quay.io": {Username: "quayuser", Password: "quaypass"},
		}},
	}}

	var _ authn.Keychain = kc

	// second secret matches
	auth, err := kc.Resolve(fakeResource{registry: "quay.io"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if auth == authn.Anonymous {
		t.Fatal("expected non-anonymous authenticator for quay.io")
	}
	authCfg, err := auth.Authorization()
	if err != nil {
		t.Fatalf("Authorization() error = %v", err)
	}
	if authCfg.Username != "quayuser" || authCfg.Password != "quaypass" {
		t.Errorf("unexpected credentials: user=%q pass=%q", authCfg.Username, authCfg.Password)
	}

	// no match degrades to anonymous
	auth, err = kc.Resolve(fakeResource{registry: "ghcr.io"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if auth != authn.Anonymous {
		t.Error("expected anonymous authenticator for unmatched registry")
	}
}

func TestPullSecretsKeychainRealResource(t *testing.T) {
	kc := &pullSecretsKeychain{configs: []dockerConfigJSON{
		{Auths: map[string]dockerConfigEntry{
			"quay.io": {Auth: base64.StdEncoding.EncodeToString([]byte("u:p"))},
		}},
	}}
	reg, err := crname.NewRegistry("quay.io")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := kc.Resolve(reg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if auth == authn.Anonymous {
		t.Error("expected non-anonymous authenticator when using name.Registry")
	}
}

// TestNewPullSecretsKeychainFromCluster loads pull secrets through the
// fake clientset: the SA links a dockerconfigjson secret; a missing SA
// degrades to an empty (anonymous) keychain.
func TestNewPullSecretsKeychainFromCluster(t *testing.T) {
	cfg := dockerConfigJSON{
		Auths: map[string]dockerConfigEntry{
			"quay.io": {Auth: base64.StdEncoding.EncodeToString([]byte("user:pass"))},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sa := &corev1.ServiceAccount{
		ObjectMeta:       metav1.ObjectMeta{Name: "builder", Namespace: "ns"},
		ImagePullSecrets: []corev1.LocalObjectReference{{Name: "pull-secret"}},
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "pull-secret", Namespace: "ns"},
		Type:       corev1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: data},
	}
	client := fake.NewSimpleClientset(sa, secret)

	kc := newPullSecretsKeychain(client, "ns", "builder")
	auth, err := kc.Resolve(fakeResource{registry: "quay.io"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if auth == authn.Anonymous {
		t.Error("expected pull-secret credentials to resolve for quay.io")
	}

	// missing service account degrades, never errors
	empty := newPullSecretsKeychain(client, "ns", "does-not-exist")
	auth, err = empty.Resolve(fakeResource{registry: "quay.io"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if auth != authn.Anonymous {
		t.Error("expected anonymous authenticator when the SA is missing")
	}
}
