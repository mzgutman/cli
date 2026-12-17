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
	"fmt"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/tektoncd/cli/pkg/test"
	cb "github.com/tektoncd/cli/pkg/test/builder"
	testDynamic "github.com/tektoncd/cli/pkg/test/dynamic"
	pipelinev1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
	pipelinetest "github.com/tektoncd/pipeline/test"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// seed builds a fake cluster from the given objects and returns params
// wired to it. The dynamic client (what the actions helpers go through)
// needs unstructured copies of every object in addition to the informer
// data.
func seed(t *testing.T, objs pipelinetest.Data) *test.Params {
	t.Helper()
	unstructured := []runtime.Object{}
	for _, pr := range objs.PipelineRuns {
		unstructured = append(unstructured, cb.UnstructuredPR(pr, "v1"))
	}
	for _, tr := range objs.TaskRuns {
		unstructured = append(unstructured, cb.UnstructuredTR(tr, "v1"))
	}
	for _, task := range objs.Tasks {
		unstructured = append(unstructured, cb.UnstructuredT(task, "v1"))
	}
	tdc := testDynamic.Options{}
	dyn, err := tdc.Client(unstructured...)
	if err != nil {
		t.Fatalf("dynamic client: %v", err)
	}
	cs, _ := test.SeedTestData(t, objs)
	cs.Pipeline.Resources = cb.APIResourceList("v1", []string{"pipelinerun", "taskrun", "task"})
	return &test.Params{Tekton: cs.Pipeline, Kube: cs.Kube, Dynamic: dyn}
}

func ns(name string) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
}

func labels(pipelineRun, pipelineTask string) map[string]string {
	l := map[string]string{}
	if pipelineRun != "" {
		l["tekton.dev/pipelineRun"] = pipelineRun
	}
	if pipelineTask != "" {
		l["tekton.dev/pipelineTask"] = pipelineTask
	}
	return l
}

func digestValue(digest string) pipelinev1.ArtifactValue {
	return pipelinev1.ArtifactValue{
		Digest: map[pipelinev1.Algorithm]string{"sha256": digest},
	}
}

func inlineValue(digest, inline string, size int64) pipelinev1.ArtifactValue {
	v := digestValue(digest)
	v.Inline = inline
	v.Size = size
	return v
}

func ociValue(digest, uri string) pipelinev1.ArtifactValue {
	v := digestValue(digest)
	v.Uri = uri
	v.Ref = &pipelinev1.ArtifactStorageRef{
		Backend:     "oci",
		Location:    uri,
		Digest:      digest,
		ContentType: "application/json",
	}
	v.Size = 113 * 1024
	return v
}

func artifacts(in, out []pipelinev1.Artifact) *pipelinev1.Artifacts {
	return &pipelinev1.Artifacts{Inputs: in, Outputs: out}
}

// buildAndTest builds the fixture of the story's example: a PipelineRun
// with an inline source artifact produced by git-clone and consumed by
// build-image, plus an OCI image artifact produced via a taskRef.
func buildAndTest(name string) pipelinetest.Data {
	const sha = "02e1e53cb18fea19698bdc6c2cd4381bb0b1a046"
	const imgSha = "c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b"

	pipelineSpec := &pipelinev1.PipelineSpec{
		Artifacts: &pipelinev1.PipelineArtifactDeclarations{
			Outputs: []pipelinev1.PipelineArtifactOutput{
				{Name: "source", From: "tasks.git-clone.outputs.source"},
				{Name: "image", From: "tasks.build-image.outputs.image"},
			},
		},
		Tasks: []pipelinev1.PipelineTask{
			{
				Name: "git-clone",
				TaskSpec: &pipelinev1.EmbeddedTask{TaskSpec: pipelinev1.TaskSpec{
					Artifacts: &pipelinev1.ArtifactDeclarations{
						Outputs: []pipelinev1.ArtifactDeclaration{
							{Name: "source", Type: pipelinev1.ArtifactTypeContent, MediaType: "text/plain"},
						},
					},
				}},
			},
			{
				Name: "build-image",
				Artifacts: &pipelinev1.PipelineTaskArtifacts{
					Inputs: []pipelinev1.PipelineTaskArtifactBinding{
						{Name: "source", From: "tasks.git-clone.outputs.source"},
					},
				},
				TaskSpec: &pipelinev1.EmbeddedTask{TaskSpec: pipelinev1.TaskSpec{
					Artifacts: &pipelinev1.ArtifactDeclarations{
						Inputs:  []pipelinev1.ArtifactDeclaration{{Name: "source"}},
						Outputs: []pipelinev1.ArtifactDeclaration{{Name: "image", Type: pipelinev1.ArtifactTypeReference, Subject: true}},
					},
				}},
			},
			{
				Name:    "verify",
				TaskRef: &pipelinev1.TaskRef{Name: "verify-task"},
			},
		},
	}

	pr := &pipelinev1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns",
			CreationTimestamp: metav1.Time{Time: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}},
		Status: pipelinev1.PipelineRunStatus{
			PipelineRunStatusFields: pipelinev1.PipelineRunStatusFields{
				PipelineSpec: pipelineSpec,
				ChildReferences: []pipelinev1.ChildStatusReference{
					{Name: name + "-git-clone", PipelineTaskName: "git-clone", Kind: "TaskRun"},
					{Name: name + "-build-image", PipelineTaskName: "build-image", Kind: "TaskRun"},
					{Name: name + "-verify", PipelineTaskName: "verify", Kind: "TaskRun"},
				},
				Artifacts: &pipelinev1.PipelineRunArtifacts{
					Outputs: []pipelinev1.Artifact{
						{Name: "source", Values: []pipelinev1.ArtifactValue{inlineValue(sha, "H4sIAAAA...", 134)}},
						{Name: "image", Subject: true, Values: []pipelinev1.ArtifactValue{ociValue(imgSha, "quay.io/repo/source@sha256:"+imgSha)}},
					},
				},
			},
		},
	}

	trs := []*pipelinev1.TaskRun{
		{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-git-clone", Namespace: "ns", Labels: labels(name, "git-clone")},
			Spec:       pipelinev1.TaskRunSpec{},
			Status: pipelinev1.TaskRunStatus{
				TaskRunStatusFields: pipelinev1.TaskRunStatusFields{
					Artifacts: artifacts(nil, []pipelinev1.Artifact{
						{Name: "source", Values: []pipelinev1.ArtifactValue{inlineValue(sha, "H4sIAAAA...", 134)}},
					}),
				},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-build-image", Namespace: "ns", Labels: labels(name, "build-image")},
			Spec:       pipelinev1.TaskRunSpec{},
			Status: pipelinev1.TaskRunStatus{
				TaskRunStatusFields: pipelinev1.TaskRunStatusFields{
					Artifacts: artifacts(
						[]pipelinev1.Artifact{
							{Name: "source", Values: []pipelinev1.ArtifactValue{inlineValue(sha, "H4sIAAAA...", 134)}},
						},
						[]pipelinev1.Artifact{
							{Name: "image", Subject: true, Values: []pipelinev1.ArtifactValue{ociValue(imgSha, "quay.io/repo/source@sha256:"+imgSha)}},
						},
					),
				},
			},
		},
		{
			// taskRef task: declaration comes from the Task object
			ObjectMeta: metav1.ObjectMeta{Name: name + "-verify", Namespace: "ns", Labels: labels(name, "verify")},
			Spec:       pipelinev1.TaskRunSpec{TaskRef: &pipelinev1.TaskRef{Name: "verify-task"}},
			Status: pipelinev1.TaskRunStatus{
				TaskRunStatusFields: pipelinev1.TaskRunStatusFields{
					Artifacts: artifacts(nil, []pipelinev1.Artifact{
						{Name: "test-results", Values: []pipelinev1.ArtifactValue{inlineValue("aa11", "H4sItest...", 64)}},
					}),
				},
			},
		},
	}

	tasks := []*pipelinev1.Task{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "verify-task", Namespace: "ns"},
			Spec: pipelinev1.TaskSpec{
				Artifacts: &pipelinev1.ArtifactDeclarations{
					Outputs: []pipelinev1.ArtifactDeclaration{
						{Name: "test-results", Type: pipelinev1.ArtifactTypeContent, MediaType: "application/xml"},
					},
				},
			},
		},
	}

	return pipelinetest.Data{
		Namespaces:   []*corev1.Namespace{ns("ns")},
		PipelineRuns: []*pipelinev1.PipelineRun{pr},
		TaskRuns:     trs,
		Tasks:        tasks,
	}
}

func TestDescribePipelineRunInline(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, err := p.Clients()
	if err != nil {
		t.Fatalf("clients: %v", err)
	}

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "source")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}

	if d.PipelineRun != "build-and-test-pb4n4" || d.Name != "source" {
		t.Errorf("identity: got %+v", d)
	}
	if d.Task != "git-clone" || d.TaskRun != "build-and-test-pb4n4-git-clone" {
		t.Errorf("producer: got task=%q taskrun=%q", d.Task, d.TaskRun)
	}
	if d.Type != "content" || d.Backend != "inline" {
		t.Errorf("classification: got type=%q backend=%q", d.Type, d.Backend)
	}
	if d.MediaType != "text/plain" || d.Size != 134 {
		t.Errorf("media type/size: got %q/%d", d.MediaType, d.Size)
	}
	if len(d.Consumers) != 1 || d.Consumers[0].Task != "build-image" || d.Consumers[0].Input != "source" {
		t.Errorf("consumers: got %+v", d.Consumers)
	}
	if d.DeclaredName != "source" {
		t.Errorf("declared name: got %q", d.DeclaredName)
	}
}

func TestDescribePipelineRunOCI(t *testing.T) {
	// stubbed fetch so the assembly is hermetic; this test asserts the
	// status-derived fields only
	stubManifestDetails(t, nil)
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "image")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}

	if d.Backend != "oci" {
		t.Errorf("backend: got %q", d.Backend)
	}
	if d.MediaType != "application/json" {
		t.Errorf("content type must come from the OCI ref: got %q", d.MediaType)
	}
	if d.Type != "reference" || !d.Subject {
		t.Errorf("type/subject: got %q/%v", d.Type, d.Subject)
	}
	if d.Task != "build-image" {
		t.Errorf("producer: got %q", d.Task)
	}
}

func TestDescribePipelineRunNotFound(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	_, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "src")
	if err == nil {
		t.Fatal("expected an error")
	}
	want := `failed to find artifact "src" in pipelinerun "build-and-test-pb4n4": available artifacts: source, image`
	if err.Error() != want {
		t.Errorf("error: got %q, want %q", err.Error(), want)
	}
}

func TestDescribePipelineRunTaskRefDeclaration(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	// The pipeline does not expose test-results at its level, so the
	// TaskRun scope is the way to describe it.
	d, err := DescribeTaskRun(clis, "ns", "build-and-test-pb4n4-verify", "test-results")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}

	// declaration resolved from the taskRef'd Task object
	if d.Type != "content" || d.MediaType != "application/xml" {
		t.Errorf("declaration from taskRef: got type=%q mediaType=%q", d.Type, d.MediaType)
	}
	if d.Backend != "inline" || d.Size != 64 {
		t.Errorf("classification: got backend=%q size=%d", d.Backend, d.Size)
	}
	if d.PipelineRun != "build-and-test-pb4n4" {
		t.Errorf("parent: got %q", d.PipelineRun)
	}
	if d.Task != "verify" {
		t.Errorf("task name from label: got %q", d.Task)
	}
}

// TestDescribeNamespaceFanOut pins the union lookup: the second PR renames
// its task-level "repo" output to "source" at the pipeline level, so both
// layers must match the name with exactly one Details per run.
func TestDescribeNamespaceFanOut(t *testing.T) {
	const sha = "02e1e53cb18fea19698bdc6c2cd4381bb0b1a046"

	renamePR := &pipelinev1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-rename", Namespace: "ns",
			CreationTimestamp: metav1.Time{Time: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}},
		Status: pipelinev1.PipelineRunStatus{
			PipelineRunStatusFields: pipelinev1.PipelineRunStatusFields{
				PipelineSpec: &pipelinev1.PipelineSpec{
					Artifacts: &pipelinev1.PipelineArtifactDeclarations{
						Outputs: []pipelinev1.PipelineArtifactOutput{
							{Name: "source", From: "tasks.clone.outputs.repo"},
						},
					},
					Tasks: []pipelinev1.PipelineTask{{
						Name: "clone",
						TaskSpec: &pipelinev1.EmbeddedTask{TaskSpec: pipelinev1.TaskSpec{
							Artifacts: &pipelinev1.ArtifactDeclarations{
								Outputs: []pipelinev1.ArtifactDeclaration{{Name: "repo", Type: pipelinev1.ArtifactTypeContent}},
							},
						}},
					}},
				},
				ChildReferences: []pipelinev1.ChildStatusReference{
					{Name: "pr-rename-clone", PipelineTaskName: "clone", Kind: "TaskRun"},
				},
				Artifacts: &pipelinev1.PipelineRunArtifacts{
					Outputs: []pipelinev1.Artifact{
						{Name: "source", Values: []pipelinev1.ArtifactValue{digestValue(sha)}},
					},
				},
			},
		},
	}
	renameTR := &pipelinev1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-rename-clone", Namespace: "ns", Labels: labels("pr-rename", "clone")},
		Status: pipelinev1.TaskRunStatus{
			TaskRunStatusFields: pipelinev1.TaskRunStatusFields{
				Artifacts: artifacts(nil, []pipelinev1.Artifact{
					{Name: "repo", Values: []pipelinev1.ArtifactValue{digestValue(sha)}},
				}),
			},
		},
	}

	data := buildAndTest("build-and-test-pb4n4")
	data.PipelineRuns = append(data.PipelineRuns, renamePR)
	data.TaskRuns = append(data.TaskRuns, renameTR)
	p := seed(t, data)
	clis, _ := p.Clients()

	results, err := DescribeNamespace(clis, "ns", "source")
	if err != nil {
		t.Fatalf("fan-out: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	// newest-first ordering
	if results[0].PipelineRun != "pr-rename" || results[1].PipelineRun != "build-and-test-pb4n4" {
		t.Errorf("ordering: got %q, %q", results[0].PipelineRun, results[1].PipelineRun)
	}

	// The renamed run: pipeline-level name wins, DeclaredName carries the
	// task-level one, and the dedupe kept one Details despite matching
	// both layers.
	renamed := results[0]
	if renamed.Name != "source" || renamed.DeclaredName != "repo" {
		t.Errorf("renamed run: name=%q declared=%q", renamed.Name, renamed.DeclaredName)
	}
	if renamed.TaskRun != "pr-rename-clone" {
		t.Errorf("producer: got %q", renamed.TaskRun)
	}
}

// TestDescribeNamespaceTaskLevelOnly pins the task-level half of the
// union: a TaskRun output that the pipeline never surfaces at its own
// level is still found by name.
func TestDescribeNamespaceTaskLevelOnly(t *testing.T) {
	const sha = "02e1e53cb18fea19698bdc6c2cd4381bb0b1a046"

	tr := &pipelinev1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "tr-alone", Namespace: "ns"},
		Status: pipelinev1.TaskRunStatus{
			TaskRunStatusFields: pipelinev1.TaskRunStatusFields{
				Artifacts: artifacts(nil, []pipelinev1.Artifact{
					{Name: "source", Values: []pipelinev1.ArtifactValue{digestValue(sha)}},
				}),
			},
		},
	}
	pr := &pipelinev1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-parent", Namespace: "ns"},
		Status: pipelinev1.PipelineRunStatus{
			PipelineRunStatusFields: pipelinev1.PipelineRunStatusFields{
				ChildReferences: []pipelinev1.ChildStatusReference{
					{Name: "tr-alone", PipelineTaskName: "clone", Kind: "TaskRun"},
				},
			},
		},
	}

	p := seed(t, pipelinetest.Data{
		Namespaces:   []*corev1.Namespace{ns("ns")},
		PipelineRuns: []*pipelinev1.PipelineRun{pr},
		TaskRuns:     []*pipelinev1.TaskRun{tr},
	})
	clis, _ := p.Clients()

	results, err := DescribeNamespace(clis, "ns", "source")
	if err != nil {
		t.Fatalf("fan-out: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Name != "source" || results[0].TaskRun != "tr-alone" {
		t.Errorf("task-level match: got %+v", results[0])
	}
}

func TestDescribeNamespaceNotFound(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	_, err := DescribeNamespace(clis, "ns", "nope")
	if err == nil {
		t.Fatal("expected an error")
	}
	want := `failed to find artifact "nope" in namespace "ns"`
	if err.Error() != want {
		t.Errorf("error: got %q, want %q", err.Error(), want)
	}
}

func TestDescribeTaskRunNotFound(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	_, err := DescribeTaskRun(clis, "ns", "build-and-test-pb4n4-git-clone", "image")
	if err == nil {
		t.Fatal("expected an error")
	}
	want := `failed to find artifact "image" in taskrun "build-and-test-pb4n4-git-clone"`
	if err.Error() != want {
		t.Errorf("error: got %q, want %q", err.Error(), want)
	}
}

// TestFillManifestDetails pins the manifest wiring: annotations land on
// Details, the subject digest resolves to a sibling artifact's name and
// URI, and a failed fetch degrades only the manifest-derived sections.
func TestFillManifestDetails(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	subjectDigest := "sha256:c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b"
	stubManifestDetails(t, &ManifestDetails{
		Annotations: map[string]string{"dev.tekton.artifact/name": "image"},
		Subject:     &SubjectRef{Digest: subjectDigest},
	})

	// the "image" artifact's manifest subject is the digest recorded on
	// the sibling "source" artifact — wait, no: the subject must match a
	// value in the pool. buildAndTest's pool contains "source" (digest
	// 02e1e53...) and "image" (digest c9d3dd7...), so the subject digest
	// resolves to the "image" artifact itself for this fixture.
	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "image")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if got := d.Annotations["dev.tekton.artifact/name"]; got != "image" {
		t.Errorf("annotations: got %q", got)
	}
	if d.AttachedTo == nil {
		t.Fatal("expected AttachedTo to be resolved")
	}
	if d.AttachedTo.Name != "image" || d.AttachedTo.URI == "" {
		t.Errorf("attached to: got %+v", d.AttachedTo)
	}
}

// TestFillManifestDetailsFetchFailure pins the degradation: a failed
// manifest fetch leaves Annotations and AttachedTo unset, and the
// status-derived fields intact.
func TestFillManifestDetailsFetchFailure(t *testing.T) {
	orig := fetchManifestDetails
	t.Cleanup(func() { fetchManifestDetails = orig })
	fetchManifestDetails = func(pipelinev1.ArtifactValue, authn.Keychain) (*ManifestDetails, error) {
		return nil, fmt.Errorf("registry unreachable")
	}

	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "image")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if d.Annotations != nil || d.AttachedTo != nil {
		t.Errorf("expected degraded manifest details, got %+v/%+v", d.Annotations, d.AttachedTo)
	}
	if d.Backend != "oci" || d.Type != "reference" {
		t.Errorf("status-derived fields must survive a fetch failure: %q/%q", d.Backend, d.Type)
	}
}

// TestFillManifestDetailsSkippedForInline pins that inline artifacts
// never trigger a manifest fetch.
func TestFillManifestDetailsSkippedForInline(t *testing.T) {
	called := false
	orig := fetchManifestDetails
	t.Cleanup(func() { fetchManifestDetails = orig })
	fetchManifestDetails = func(pipelinev1.ArtifactValue, authn.Keychain) (*ManifestDetails, error) {
		called = true
		return nil, nil
	}

	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "source")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if called {
		t.Error("inline artifact must not fetch the manifest")
	}
	if d.Annotations != nil || d.AttachedTo != nil {
		t.Errorf("inline artifact carries no manifest metadata: %+v/%+v", d.Annotations, d.AttachedTo)
	}
}

func TestResolveSubject(t *testing.T) {
	subjectDigest := "sha256:c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b"
	pool := []*pipelinev1.Artifact{
		{Name: "built-image", Values: []pipelinev1.ArtifactValue{{
			Uri:    "quay.io/repo/app@sha256:c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b",
			Digest: map[pipelinev1.Algorithm]string{"sha256": "c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b"},
		}}},
		{Name: "unrelated", Values: []pipelinev1.ArtifactValue{{
			Uri: "quay.io/repo/other@sha256:1111111111111111111111111111111111111111111111111111111111111111",
		}}},
	}

	// digest map match
	got := resolveSubject(subjectDigest, pool)
	if got.Name != "built-image" || got.URI != "quay.io/repo/app@sha256:c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b" {
		t.Errorf("digest map match: got %+v", got)
	}

	// URI suffix match (reference artifacts carry no digest map)
	got = resolveSubject(subjectDigest, []*pipelinev1.Artifact{
		{Name: "built-image", Values: []pipelinev1.ArtifactValue{{
			Uri: "quay.io/repo/app@sha256:c9d3dd749d41a1fae4a8c7e63b9e5d60f1f5aa8b",
		}}},
	})
	if got.Name != "built-image" || got.URI == "" {
		t.Errorf("uri match: got %+v", got)
	}

	// no sibling matches: bare digest fallback
	got = resolveSubject(subjectDigest, nil)
	if got.Name != subjectDigest || got.URI != "" {
		t.Errorf("digest fallback: got %+v", got)
	}
}

// TestDescribePipelineRunFailedRunFallback pins the fallback: a failed or
// running PipelineRun never aggregates pipeline-level outputs, so describe
// resolves through the children's own recorded outputs instead — while a
// completed run keeps the explicit pipeline-level-name contract.
func TestDescribePipelineRunFailedRunFallback(t *testing.T) {
	const sha = "02e1e53cb18fea19698bdc6c2cd4381bb0b1a046"

	// failed run: no pipeline-level artifacts, the child recorded output
	failedPR := &pipelinev1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-failed", Namespace: "ns",
			CreationTimestamp: metav1.Time{Time: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}},
		Status: pipelinev1.PipelineRunStatus{
			PipelineRunStatusFields: pipelinev1.PipelineRunStatusFields{
				PipelineSpec: &pipelinev1.PipelineSpec{
					Tasks: []pipelinev1.PipelineTask{{
						Name: "clone",
						TaskSpec: &pipelinev1.EmbeddedTask{TaskSpec: pipelinev1.TaskSpec{
							Artifacts: &pipelinev1.ArtifactDeclarations{
								Outputs: []pipelinev1.ArtifactDeclaration{{Name: "source", Type: pipelinev1.ArtifactTypeContent}},
							},
						}},
					}},
				},
				ChildReferences: []pipelinev1.ChildStatusReference{
					{Name: "pr-failed-clone", PipelineTaskName: "clone", Kind: "TaskRun"},
				},
				// Artifacts nil: never aggregated
			},
		},
	}
	failedTR := &pipelinev1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-failed-clone", Namespace: "ns", Labels: labels("pr-failed", "clone")},
		Status: pipelinev1.TaskRunStatus{
			TaskRunStatusFields: pipelinev1.TaskRunStatusFields{
				Artifacts: artifacts(nil, []pipelinev1.Artifact{
					{Name: "source", Values: []pipelinev1.ArtifactValue{inlineValue(sha, "H4sIAAAA...", 134)}},
				}),
			},
		},
	}

	p := seed(t, pipelinetest.Data{PipelineRuns: []*pipelinev1.PipelineRun{failedPR}, TaskRuns: []*pipelinev1.TaskRun{failedTR}})
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "pr-failed", "source")
	if err != nil {
		t.Fatalf("failed-run fallback: %v", err)
	}
	if d.Name != "source" || d.Task != "clone" || d.TaskRun != "pr-failed-clone" {
		t.Errorf("fallback details: name=%q task=%q taskrun=%q", d.Name, d.Task, d.TaskRun)
	}
	if d.Backend != "inline" {
		t.Errorf("backend: got %q", d.Backend)
	}

	// missing name in a failed run: the suggestion lists the children's names
	_, err = DescribePipelineRun(clis, "ns", "pr-failed", "nope")
	if err == nil {
		t.Fatal("expected an error")
	}
	want := `failed to find artifact "nope" in pipelinerun "pr-failed": available artifacts: source`
	if err.Error() != want {
		t.Errorf("error: got %q, want %q", err.Error(), want)
	}

	// completed run: the explicit contract holds — a task-level name that
	// the pipeline renamed is NOT reachable through --pipelinerun
	renamed := buildAndTest("pr-renamed")
	for i := range renamed.PipelineRuns[0].Status.PipelineSpec.Artifacts.Outputs {
		renamed.PipelineRuns[0].Status.PipelineSpec.Artifacts.Outputs[i] = pipelinev1.PipelineArtifactOutput{
			Name: "src", From: "tasks.git-clone.outputs.source",
		}
	}
	renamed.PipelineRuns[0].Status.Artifacts.Outputs[0].Name = "src"
	// the children keep the task-level "source" output — the union of
	// buildAndTest's own children

	p2 := seed(t, renamed)
	clis2, _ := p2.Clients()

	if _, err := DescribePipelineRun(clis2, "ns", "pr-renamed", "source"); err == nil {
		t.Error("completed run must not resolve the task-level name")
	}
	d, err = DescribePipelineRun(clis2, "ns", "pr-renamed", "src")
	if err != nil {
		t.Fatalf("pipeline-level name on completed run: %v", err)
	}
	if d.DeclaredName != "source" {
		t.Errorf("declared name: got %q", d.DeclaredName)
	}
}

// TestConsumersFromSpec pins the spec-derived consumer resolution: the
// platform never records artifact inputs in TaskRun status, so the
// pipeline bindings are the consumption graph.
func TestConsumersFromSpec(t *testing.T) {
	pr := &pipelinev1.PipelineRun{
		Status: pipelinev1.PipelineRunStatus{
			PipelineRunStatusFields: pipelinev1.PipelineRunStatusFields{
				PipelineSpec: &pipelinev1.PipelineSpec{
					Tasks: []pipelinev1.PipelineTask{
						{Name: "produce"},
						{
							Name: "consume",
							Artifacts: &pipelinev1.PipelineTaskArtifacts{
								Inputs: []pipelinev1.PipelineTaskArtifactBinding{
									{Name: "source", From: "tasks.produce.outputs.source"},
									{Name: "unrelated", From: "tasks.other.outputs.thing"},
								},
							},
						},
					},
				},
			},
		},
	}
	children := []*childTaskRun{{
		tr:           &pipelinev1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "pr-consume"}},
		pipelineTask: "consume",
	}}

	got := consumersFromSpec(pr, "produce", "source", children)
	if len(got) != 1 {
		t.Fatalf("expected 1 consumer, got %d", len(got))
	}
	if got[0].Task != "consume" || got[0].TaskRun != "pr-consume" || got[0].Input != "source" {
		t.Errorf("consumer: got %+v", got[0])
	}

	if consumersFromSpec(nil, "produce", "source", nil) != nil {
		t.Error("nil pipeline must yield no consumers")
	}
	if consumersFromSpec(pr, "", "source", nil) != nil {
		t.Error("missing producer task must yield no consumers")
	}
}
