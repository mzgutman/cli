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
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// dockerConfigJSON mirrors the structure of a .dockerconfigjson secret.
type dockerConfigJSON struct {
	Auths map[string]dockerConfigEntry `json:"auths"`
}

type dockerConfigEntry struct {
	Auth     string `json:"auth,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// pullSecretsKeychain resolves registry credentials from the
// imagePullSecrets linked to a service account, mirroring how the
// platform authenticates artifact storage access. It loads once — the
// CLI is a one-shot command, so no refresh is needed.
type pullSecretsKeychain struct {
	configs []dockerConfigJSON
}

// newPullSecretsKeychain reads the service account's pull secrets.
// Unreadable secrets (missing SA, missing secret, unknown type) degrade
// to fewer credentials, never to an error — anonymous access is the
// fallback the Resolve chain uses anyway.
func newPullSecretsKeychain(client kubernetes.Interface, namespace, serviceAccount string) *pullSecretsKeychain {
	kc := &pullSecretsKeychain{}
	if client == nil || namespace == "" {
		return kc
	}
	if serviceAccount == "" {
		serviceAccount = "default"
	}
	sa, err := client.CoreV1().ServiceAccounts(namespace).Get(context.Background(), serviceAccount, metav1.GetOptions{})
	if err != nil {
		return kc
	}
	for _, ref := range sa.ImagePullSecrets {
		secret, err := client.CoreV1().Secrets(namespace).Get(context.Background(), ref.Name, metav1.GetOptions{})
		if err != nil {
			continue
		}
		cfg, err := parseDockerSecret(secret)
		if err != nil {
			continue
		}
		kc.configs = append(kc.configs, *cfg)
	}
	return kc
}

// Resolve implements authn.Keychain.
func (k *pullSecretsKeychain) Resolve(target authn.Resource) (authn.Authenticator, error) {
	registry := target.RegistryStr()
	for _, cfg := range k.configs {
		for key, entry := range cfg.Auths {
			if registryMatch(key, registry) {
				return authn.FromConfig(authn.AuthConfig{
					Username: entry.Username,
					Password: entry.Password,
					Auth:     entry.Auth,
				}), nil
			}
		}
	}
	return authn.Anonymous, nil
}

// artifactKeychain composes the local docker/podman credentials with the
// namespace's service-account pull secrets: first match wins, anonymous
// when nothing does.
func artifactKeychain(client kubernetes.Interface, namespace, serviceAccount string) authn.Keychain {
	return authn.NewMultiKeychain(
		authn.DefaultKeychain,
		newPullSecretsKeychain(client, namespace, serviceAccount),
	)
}

// parseDockerSecret decodes kubernetes.io/dockerconfigjson and
// kubernetes.io/dockercfg secrets into the docker config shape.
func parseDockerSecret(secret *corev1.Secret) (*dockerConfigJSON, error) {
	var data []byte
	switch secret.Type {
	case corev1.SecretTypeDockerConfigJson:
		data = secret.Data[corev1.DockerConfigJsonKey]
	case corev1.SecretTypeDockercfg:
		raw := secret.Data[corev1.DockerConfigKey]
		// Wrap legacy .dockercfg format into .dockerconfigjson
		wrapped := dockerConfigJSON{Auths: map[string]dockerConfigEntry{}}
		if err := json.Unmarshal(raw, &wrapped.Auths); err != nil {
			return nil, fmt.Errorf("parse .dockercfg: %w", err)
		}
		return &wrapped, nil
	default:
		return nil, fmt.Errorf("unsupported secret type %s", secret.Type)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty %s key", corev1.DockerConfigJsonKey)
	}
	var cfg dockerConfigJSON
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse .dockerconfigjson: %w", err)
	}
	return &cfg, nil
}

// registryMatch checks if a Docker config auth key matches the target
// registry. Keys can be URLs like "https://quay.io/v1/" or bare hosts
// like "quay.io".
func registryMatch(configKey, registry string) bool {
	host := configKey
	if strings.Contains(host, "://") {
		if u, err := url.Parse(host); err == nil {
			host = u.Host
		}
	}
	host = strings.TrimSuffix(host, "/")
	host = strings.Split(host, "/")[0]
	return strings.EqualFold(host, registry)
}
