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
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	crname "github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	pipelinev1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
)

// fetchManifestDetails is the seam unit tests stub; production always
// uses FetchManifestDetails.
var fetchManifestDetails = FetchManifestDetails

// ManifestDetails carries the artifact metadata that lives on the OCI
// manifest in the registry rather than in run status: the recorded
// annotations and the subject the artifact is attached to as a referrer.
type ManifestDetails struct {
	Annotations map[string]string `json:"annotations,omitempty"`
	Subject     *SubjectRef       `json:"subject,omitempty"`
}

// SubjectRef identifies the subject of a referrer artifact.
type SubjectRef struct {
	Digest    string `json:"digest,omitempty"`
	MediaType string `json:"mediaType,omitempty"`
}

// FetchManifestDetails fetches the OCI manifest of a stored content
// artifact and returns its annotations and subject. Inline artifacts and
// reference-only artifacts have no registry manifest: (nil, nil).
func FetchManifestDetails(val pipelinev1.ArtifactValue, keychain authn.Keychain) (*ManifestDetails, error) {
	if val.Ref == nil || !strings.EqualFold(val.Ref.Backend, "oci") {
		return nil, nil
	}

	// Ref.Location is the manifest reference the provider pushed
	// (repo@<manifest digest>). Ref.Digest is the content checksum — not
	// a manifest digest — so never substitute it into the reference.
	ref, err := crname.ParseReference(val.Ref.Location)
	if err != nil {
		return nil, fmt.Errorf("parse artifact reference %q: %w", val.Ref.Location, err)
	}

	if keychain == nil {
		keychain = authn.DefaultKeychain
	}

	img, err := remote.Image(ref, remote.WithAuthFromKeychain(keychain))
	if err != nil {
		return nil, fmt.Errorf("fetch manifest: %w", err)
	}
	mf, err := img.Manifest()
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	details := &ManifestDetails{Annotations: mf.Annotations}
	if mf.Subject != nil {
		details.Subject = &SubjectRef{
			Digest:    mf.Subject.Digest.String(),
			MediaType: string(mf.Subject.MediaType),
		}
	}
	return details, nil
}
