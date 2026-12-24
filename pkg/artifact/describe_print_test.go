// Copyright © 2026 The Tekton Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package artifact

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	pipelinev1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
	"gotest.tools/v3/golden"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// stubManifestDetails replaces the manifest fetch for the test's
// lifetime, keeping the assembly hermetic: nil means no manifest data
// (degraded output), and every OCI-backed artifact gets the same canned
// details.
func stubManifestDetails(t *testing.T, md *ManifestDetails) {
	t.Helper()
	orig := fetchManifestDetails
	t.Cleanup(func() { fetchManifestDetails = orig })
	fetchManifestDetails = func(pipelinev1.ArtifactValue, authn.Keychain) (*ManifestDetails, error) {
		return md, nil
	}
}

func TestPrintDetailsInline(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "source")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}

	var buf bytes.Buffer
	if err := PrintDetails(&buf, "pipelinerun", d); err != nil {
		t.Fatalf("print: %v", err)
	}
	golden.Assert(t, buf.String(), "describe-inline.golden")
}

func TestPrintDetailsOCI(t *testing.T) {
	// the manifest fetch is stubbed so the golden is hermetic; the
	// canned annotations mirror what the platform records on the manifest
	stubManifestDetails(t, &ManifestDetails{
		Annotations: map[string]string{
			"dev.tekton.artifact/name":        "image",
			"dev.tekton.artifact/created":     "2026-12-15T10:00:00Z",
			"dev.tekton.artifact/taskrun":     "build-and-test-pb4n4-build-image",
			"dev.tekton.artifact/pipelinerun": "build-and-test-pb4n4",
			"dev.tekton.artifact/namespace":   "ns",
		},
	})
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "image")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}

	var buf bytes.Buffer
	if err := PrintDetails(&buf, "pipelinerun", d); err != nil {
		t.Fatalf("print: %v", err)
	}
	golden.Assert(t, buf.String(), "describe-oci.golden")
}

// TestPrintDetailsReferrer renders the referrer shape: an OCI content
// artifact carrying manifest annotations and attached to the run's
// subject artifact.
func TestPrintDetailsReferrer(t *testing.T) {
	d := &Details{
		Namespace:   "ns",
		PipelineRun: "build-and-test-pb4n4",
		TaskRun:     "build-and-test-pb4n4-build-image",
		Task:        "build-image",
		Name:        "provenance",
		Type:        "content",
		Backend:     "oci",
		Size:        113 * 1024,
		MediaType:   "application/json",
		Values: []pipelinev1.ArtifactValue{{
			Ref: &pipelinev1.ArtifactStorageRef{
				Backend:     "oci",
				Location:    "quay.io/repo/provenance@sha256:02e1e53cb18fea19698bdc6c2cd4381bb0b1a046",
				Digest:      "sha256:42bd420cc2f99e68e60005fa7c28fc2f60e4e04ee160d9dd3b98e72fc2954f98",
				ContentType: "application/json",
			},
		}},
		Annotations: map[string]string{
			"dev.tekton.artifact/name":        "provenance",
			"dev.tekton.artifact/created":     "2026-12-15T10:00:00Z",
			"dev.tekton.artifact/taskrun":     "build-and-test-pb4n4-build-image",
			"dev.tekton.artifact/pipelinerun": "build-and-test-pb4n4",
			"dev.tekton.artifact/namespace":   "ns",
		},
		Consumers: []Consumer{{Task: "verify", TaskRun: "build-and-test-pb4n4-verify", Input: "provenance"}},
		AttachedTo: &AttachedRef{
			Name: "built-image",
			URI:  "quay.io/repo/app@sha256:c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b",
		},
	}

	var buf bytes.Buffer
	if err := PrintDetails(&buf, "pipelinerun", d); err != nil {
		t.Fatalf("print: %v", err)
	}
	golden.Assert(t, buf.String(), "describe-referrer.golden")
}

// TestPrintDetailsList renders the namespace fan-out: PipelineRun headers
// separate the blocks so multi-run output stays unambiguous.
func TestPrintDetailsList(t *testing.T) {
	data := buildAndTest("build-and-test-pb4n4")

	newer := buildAndTest("pr-newer")
	// the newer run is newer (buildAndTest gives every run the same
	// timestamp, so the name alone would not be enough to order by)
	newer.PipelineRuns[0].CreationTimestamp = metav1.Time{Time: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
	data.PipelineRuns = append(data.PipelineRuns, newer.PipelineRuns...)
	data.TaskRuns = append(data.TaskRuns, newer.TaskRuns...)

	p := seed(t, data)
	clis, _ := p.Clients()

	details, err := DescribeNamespace(clis, "ns", "source")
	if err != nil {
		t.Fatalf("fan-out: %v", err)
	}

	var buf bytes.Buffer
	if err := PrintDetailsList(&buf, "pipelinerun", details); err != nil {
		t.Fatalf("print: %v", err)
	}
	golden.Assert(t, buf.String(), "describe-fanout.golden")
}

// TestPrintDetailsReferenceSize pins the Size rendering contract agreed
// with product: reference artifacts record no size in status (the
// platform never sees their content), so they print "-"; content
// artifacts always record a size, so a zero there is an anomaly that
// keeps printing "0 B" to stay visible.
func TestPrintDetailsReferenceSize(t *testing.T) {
	reference := &Details{
		Name:    "image",
		Type:    "reference",
		Subject: true,
		Backend: "reference",
		Values: []pipelinev1.ArtifactValue{{
			Uri:    "registry.example.com/my-app@sha256:2222222222222222222222222222222222222222222222222222222222222222",
			Digest: map[pipelinev1.Algorithm]string{"sha256": "2222222222222222222222222222222222222222222222222222222222222222"},
		}},
	}

	var buf bytes.Buffer
	if err := PrintDetails(&buf, "pipelinerun", reference); err != nil {
		t.Fatalf("print: %v", err)
	}
	if out := buf.String(); !strings.Contains(out, "Size:         -") {
		t.Errorf("expected \"Size:         -\" for a reference artifact, got:\n%s", out)
	}

	// a content artifact with a zero size is anomalous, not absent —
	// keep "0 B" so the issue surfaces
	anomalous := &Details{Name: "source", Type: "content", Backend: "inline"}
	buf.Reset()
	if err := PrintDetails(&buf, "taskrun", anomalous); err != nil {
		t.Fatalf("print: %v", err)
	}
	if out := buf.String(); !strings.Contains(out, "Size:         0 B") {
		t.Errorf("expected \"Size:         0 B\" for a sizeless content artifact, got:\n%s", out)
	}
}
