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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
	pipelinev1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
)

func TestFetchManifestDetails_NilForNonOCI(t *testing.T) {
	for _, val := range []pipelinev1.ArtifactValue{
		{Inline: "H4sIAAAA..."},
		{Ref: &pipelinev1.ArtifactStorageRef{Backend: "inline"}},
		{Uri: "quay.io/repo/img@sha256:abc"},
		{},
	} {
		details, err := FetchManifestDetails(val, nil)
		if err != nil {
			t.Fatalf("FetchManifestDetails() error = %v", err)
		}
		if details != nil {
			t.Errorf("expected nil details, got %+v", details)
		}
	}
}

// TestFetchManifestDetails_UsesManifestRefFromLocation is the regression
// test for the content/manifest digest mix-up: Ref.Digest is the content
// checksum while Ref.Location is the manifest reference the provider
// pushed (repo@<manifest digest>). Rebuilding the reference from
// Ref.Digest made remote.Image request a nonexistent manifest. The two
// digests below are deliberately different.
func TestFetchManifestDetails_UsesManifestRefFromLocation(t *testing.T) {
	sum := func(b []byte) string {
		h := sha256.Sum256(b)
		return "sha256:" + hex.EncodeToString(h[:])
	}

	subjectDigest := sum([]byte("subject"))
	mf := v1.Manifest{
		SchemaVersion: 2,
		MediaType:     types.OCIManifestSchema1,
		Config: v1.Descriptor{
			MediaType: types.OCIConfigJSON,
			Digest:    v1.Hash{Algorithm: "sha256", Hex: strings.TrimPrefix(sum([]byte("config")), "sha256:")},
			Size:      6,
		},
		Annotations: map[string]string{"dev.tekton.artifact/name": "source"},
		Subject: &v1.Descriptor{
			Digest:    v1.Hash{Algorithm: "sha256", Hex: strings.TrimPrefix(subjectDigest, "sha256:")},
			MediaType: types.OCIManifestSchema1,
			Size:      128,
		},
	}
	raw, err := json.Marshal(mf)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	manifestDigest := sum(raw)
	contentDigest := sum([]byte("artifact content")) // != manifest digest

	mux := http.NewServeMux()
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v2/":
			// registry ping
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/manifests/"+manifestDigest):
			// only the manifest reference from Ref.Location resolves;
			// the content digest pinned as a manifest must 404 — that
			// is the regression this test pins
			w.Header().Set("Content-Type", string(types.OCIManifestSchema1))
			w.Header().Set("Docker-Content-Digest", manifestDigest)
			fmt.Fprint(w, string(raw))
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	val := pipelinev1.ArtifactValue{
		Ref: &pipelinev1.ArtifactStorageRef{
			Backend:  "oci",
			Location: "localhost" + strings.TrimPrefix(srv.URL, "http://127.0.0.1") + "/repo@" + manifestDigest,
			Digest:   contentDigest,
		},
	}

	details, err := FetchManifestDetails(val, nil)
	if err != nil {
		t.Fatalf("FetchManifestDetails() error = %v", err)
	}
	if details == nil {
		t.Fatal("expected details, got nil")
	}
	if got := details.Annotations["dev.tekton.artifact/name"]; got != "source" {
		t.Errorf("annotation dev.tekton.artifact/name = %q, want %q", got, "source")
	}
	if details.Subject == nil {
		t.Fatal("expected subject on the manifest, got nil")
	}
	if got := details.Subject.Digest; got != subjectDigest {
		t.Errorf("subject digest = %q, want %q", got, subjectDigest)
	}
}
