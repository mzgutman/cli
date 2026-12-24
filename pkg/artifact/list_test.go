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
	"testing"

	"github.com/tektoncd/cli/pkg/cli"
	"github.com/tektoncd/cli/pkg/test"
	cb "github.com/tektoncd/cli/pkg/test/builder"
	testDynamic "github.com/tektoncd/cli/pkg/test/dynamic"
	pipelinepkg "github.com/tektoncd/pipeline/pkg/apis/pipeline"
	v1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
	pipelinetest "github.com/tektoncd/pipeline/test"
	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const version = "v1"

func seedClients(t *testing.T, objs []runtime.Object, ns string) *cli.Clients {
	t.Helper()
	cs, _ := test.SeedTestData(t, pipelinetest.Data{Namespaces: []*corev1.Namespace{{ObjectMeta: metav1.ObjectMeta{Name: ns}}}})
	cs.Pipeline.Resources = cb.APIResourceList(version, []string{"pipelinerun", "taskrun"})

	tdc := testDynamic.Options{}
	dc, err := tdc.Client(objs...)
	assert.NilError(t, err)

	p := &test.Params{Tekton: cs.Pipeline, Kube: cs.Kube, Dynamic: dc}
	p.SetNamespace(ns)
	clients, err := p.Clients()
	assert.NilError(t, err)
	return clients
}

func TestItemsFromTaskRun_DeclaredTypes(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "build-image"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				TaskSpec: &v1.TaskSpec{
					Artifacts: &v1.ArtifactDeclarations{
						Outputs: []v1.ArtifactDeclaration{
							{Name: "images", Type: v1.ArtifactTypeContent, MediaType: "application/json"},
							{Name: "built-image", Type: v1.ArtifactTypeReference},
						},
					},
				},
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{
						{
							Name:    "images",
							Subject: false,
							Values:  []v1.ArtifactValue{{Size: 256, Uri: "data:application/json;base64,e30="}},
						},
						{
							Name:    "built-image",
							Subject: true,
							Values: []v1.ArtifactValue{{
								Digest: map[v1.Algorithm]string{"sha256": "abc123"},
								Uri:    "gcr.io/foo/bar@sha256:abc123",
							}},
						},
					},
				},
			},
		},
	}

	items := itemsFromTaskRun(tr, "build-image")
	assert.Equal(t, len(items), 2)

	// Output order is preserved as recorded on the TaskRun, not re-sorted.
	assert.Equal(t, items[0].Name, "images")
	assert.Equal(t, items[0].Type, TypeContent)
	assert.Equal(t, items[0].Subject, false)
	assert.Equal(t, items[0].SizeBytes, int64(256))
	assert.Equal(t, items[0].MediaType, "application/json")

	assert.Equal(t, items[1].Name, "built-image")
	assert.Equal(t, items[1].Type, TypeReference)
	assert.Equal(t, items[1].Subject, true)
	assert.Equal(t, items[1].SizeBytes, int64(0))
	assert.Equal(t, items[1].Digest, "sha256:abc123")
}

func TestItemsFromTaskRun_NoDeclarationFallsBackToValueShape(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "run-tests"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{
						{
							Name:   "coverage",
							Values: []v1.ArtifactValue{{Size: 1100, Ref: &v1.ArtifactStorageRef{ContentType: "text/plain"}}},
						},
						{
							Name:   "source-ref",
							Values: []v1.ArtifactValue{{Digest: map[v1.Algorithm]string{"sha256": "deadbeef"}, Uri: "git+https://example.com/repo"}},
						},
					},
				},
			},
		},
	}

	items := itemsFromTaskRun(tr, "run-tests")
	assert.Equal(t, len(items), 2)

	assert.Equal(t, items[0].Name, "coverage")
	assert.Equal(t, items[0].Type, TypeContent)
	assert.Equal(t, items[0].MediaType, "text/plain")

	assert.Equal(t, items[1].Name, "source-ref")
	assert.Equal(t, items[1].Type, TypeReference)
}

func TestItemsFromTaskRun_InlineContentLocation(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "run-tests"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{
						{
							Name:   "report",
							Values: []v1.ArtifactValue{{Size: 42, Inline: "hello"}},
						},
					},
				},
			},
		},
	}

	items := itemsFromTaskRun(tr, "run-tests")
	assert.Equal(t, len(items), 1)
	assert.Equal(t, items[0].Location, "inline")
}

func TestItemsFromTaskRun_NilArtifacts(t *testing.T) {
	tr := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "no-artifacts"}}
	assert.Equal(t, len(itemsFromTaskRun(tr, "no-artifacts")), 0)
}

func TestTaskNameForTaskRun(t *testing.T) {
	withLabel := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{
		Name:   "pr-build-image",
		Labels: map[string]string{pipelinepkg.PipelineTaskLabelKey: "build-image"},
	}}
	assert.Equal(t, taskNameForTaskRun(withLabel), "build-image")

	withRef := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "tr-1"},
		Spec:       v1.TaskRunSpec{TaskRef: &v1.TaskRef{Name: "git-clone"}},
	}
	assert.Equal(t, taskNameForTaskRun(withRef), "git-clone")

	bare := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "standalone"}}
	assert.Equal(t, taskNameForTaskRun(bare), "standalone")
}

func TestFilterByType(t *testing.T) {
	items := []Item{{Name: "a", Type: TypeContent}, {Name: "b", Type: TypeReference}}

	assert.Equal(t, len(FilterByType(items, "")), 2)
	assert.Equal(t, len(FilterByType(items, TypeContent)), 1)
	assert.Equal(t, FilterByType(items, TypeContent)[0].Name, "a")
	assert.Equal(t, len(FilterByType(items, TypeReference)), 1)
}

func TestArtifactDeclarationsByName_InputsFallback(t *testing.T) {
	ts := &v1.TaskSpec{
		Artifacts: &v1.ArtifactDeclarations{
			Outputs: []v1.ArtifactDeclaration{
				{Name: "images", Type: v1.ArtifactTypeContent},
			},
			Inputs: []v1.ArtifactDeclaration{
				{Name: "images", Type: v1.ArtifactTypeReference}, // shadowed by the Outputs declaration
				{Name: "source", Type: v1.ArtifactTypeReference},
			},
		},
	}

	decls := artifactDeclarationsByName(ts)
	assert.Equal(t, len(decls), 2)
	assert.Equal(t, decls["images"].Type, v1.ArtifactTypeContent)
	assert.Equal(t, decls["source"].Type, v1.ArtifactTypeReference)
}

func TestArtifactDeclarationsByName_NilTaskSpecOrArtifacts(t *testing.T) {
	assert.Equal(t, len(artifactDeclarationsByName(nil)), 0)
	assert.Equal(t, len(artifactDeclarationsByName(&v1.TaskSpec{})), 0)
}

func TestPrimaryDigest(t *testing.T) {
	assert.Equal(t, primaryDigest(nil), "")
	assert.Equal(t, primaryDigest(map[v1.Algorithm]string{}), "")
	assert.Equal(t, primaryDigest(map[v1.Algorithm]string{"sha256": "abc123"}), "sha256:abc123")
	assert.Equal(t, primaryDigest(map[v1.Algorithm]string{"sha512": "def456", "sha1": "ghi789"}), "sha1:ghi789")
	assert.Equal(t, primaryDigest(map[v1.Algorithm]string{"sha1": "ghi789", "sha256": "abc123"}), "sha256:abc123")
}

func TestListForTaskRun(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "git-clone", Namespace: "foo"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{Size: 10}}}},
				},
			},
		},
	}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredTR(tr, version)}, "foo")

	items, err := ListForTaskRun(clients, "git-clone", "foo")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 1)
	assert.Equal(t, items[0].Name, "source")
	assert.Equal(t, items[0].Task, "git-clone")
}

func TestListForTaskRun_NotFound(t *testing.T) {
	clients := seedClients(t, nil, "foo")

	_, err := ListForTaskRun(clients, "missing", "foo")
	assert.ErrorContains(t, err, `failed to get TaskRun "missing"`)
}

func TestListForTaskRun_CrossNamespace_Ambiguous(t *testing.T) {
	first := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "dup", Namespace: "ns1"}}
	second := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "dup", Namespace: "ns2"}}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredTR(first, version), cb.UnstructuredTR(second, version)}, "foo")

	_, err := ListForTaskRun(clients, "dup", "")
	assert.ErrorContains(t, err, `found 2 TaskRuns named "dup"`)
}

func TestListForTaskRun_CrossNamespace_Found(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "git-clone", Namespace: "bar"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{Size: 10}}}},
				},
			},
		},
	}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredTR(tr, version)}, "foo")

	items, err := ListForTaskRun(clients, "git-clone", "")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 1)
}

func TestListForTaskRun_CrossNamespace_NotFound(t *testing.T) {
	clients := seedClients(t, nil, "foo")

	_, err := ListForTaskRun(clients, "missing", "")
	assert.ErrorContains(t, err, `no TaskRun named "missing" found in any namespace`)
}

func TestListForPipelineRun_SkipsNonTaskRunChildren(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "git-clone", Namespace: "foo"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{Size: 10}}}},
				},
			},
		},
	}
	pr := &v1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-1", Namespace: "foo"},
		Status: v1.PipelineRunStatus{
			PipelineRunStatusFields: v1.PipelineRunStatusFields{
				ChildReferences: []v1.ChildStatusReference{
					{TypeMeta: runtime.TypeMeta{Kind: "TaskRun"}, Name: "git-clone", PipelineTaskName: "git-clone"},
					{TypeMeta: runtime.TypeMeta{Kind: "Run"}, Name: "some-custom-run", PipelineTaskName: "custom-task"},
				},
			},
		},
	}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredPR(pr, version), cb.UnstructuredTR(tr, version)}, "foo")

	items, err := ListForPipelineRun(clients, "pr-1", "foo")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 1)
	assert.Equal(t, items[0].Task, "git-clone")
}

func TestListForPipelineRun_NotFound(t *testing.T) {
	clients := seedClients(t, nil, "foo")

	_, err := ListForPipelineRun(clients, "missing", "foo")
	assert.ErrorContains(t, err, `failed to get PipelineRun "missing"`)
}

func TestListForPipelineRun_CrossNamespace_Found(t *testing.T) {
	pr := &v1.PipelineRun{ObjectMeta: metav1.ObjectMeta{Name: "pr-1", Namespace: "bar"}}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredPR(pr, version)}, "foo")

	items, err := ListForPipelineRun(clients, "pr-1", "")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 0)
}

func TestListForPipelineRun_CrossNamespace_NotFound(t *testing.T) {
	clients := seedClients(t, nil, "foo")

	_, err := ListForPipelineRun(clients, "missing", "")
	assert.ErrorContains(t, err, `no PipelineRun named "missing" found in any namespace`)
}

func TestListForPipelineRun_CrossNamespace_Ambiguous(t *testing.T) {
	first := &v1.PipelineRun{ObjectMeta: metav1.ObjectMeta{Name: "dup", Namespace: "ns1"}}
	second := &v1.PipelineRun{ObjectMeta: metav1.ObjectMeta{Name: "dup", Namespace: "ns2"}}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredPR(first, version), cb.UnstructuredPR(second, version)}, "foo")

	_, err := ListForPipelineRun(clients, "dup", "")
	assert.ErrorContains(t, err, `found 2 PipelineRuns named "dup"`)
}

func TestListForAllPipelineRuns_TagsPipelineRunAndNamespace(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "git-clone", Namespace: "foo"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{Size: 10}}}},
				},
			},
		},
	}
	pr := &v1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: "pr-1", Namespace: "foo"},
		Status: v1.PipelineRunStatus{
			PipelineRunStatusFields: v1.PipelineRunStatusFields{
				ChildReferences: []v1.ChildStatusReference{
					{TypeMeta: runtime.TypeMeta{Kind: "TaskRun"}, Name: "git-clone", PipelineTaskName: "git-clone"},
				},
			},
		},
	}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredPR(pr, version), cb.UnstructuredTR(tr, version)}, "foo")

	items, err := ListForAllPipelineRuns(clients, "foo")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 1)
	assert.Equal(t, items[0].PipelineRun, "pr-1")
	assert.Equal(t, items[0].Namespace, "foo")
}

func TestListForAllPipelineRuns_AllNamespaces(t *testing.T) {
	pr1 := &v1.PipelineRun{ObjectMeta: metav1.ObjectMeta{Name: "pr-1", Namespace: "bar"}}
	pr2 := &v1.PipelineRun{ObjectMeta: metav1.ObjectMeta{Name: "pr-2", Namespace: "foo"}}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredPR(pr1, version), cb.UnstructuredPR(pr2, version)}, "foo")

	items, err := ListForAllPipelineRuns(clients, "")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 0)
}

func TestListForAllPipelineRuns_NoneFound(t *testing.T) {
	clients := seedClients(t, nil, "foo")

	items, err := ListForAllPipelineRuns(clients, "foo")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 0)
}

func TestListForAllTaskRuns_TagsTaskRunAndNamespace(t *testing.T) {
	tr := &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "git-clone", Namespace: "foo"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{Size: 10}}}},
				},
			},
		},
	}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredTR(tr, version)}, "foo")

	items, err := ListForAllTaskRuns(clients, "foo")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 1)
	assert.Equal(t, items[0].TaskRun, "git-clone")
	assert.Equal(t, items[0].Namespace, "foo")
}

func TestListForAllTaskRuns_AllNamespaces(t *testing.T) {
	tr1 := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "tr-1", Namespace: "bar"}}
	tr2 := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "tr-2", Namespace: "foo"}}
	clients := seedClients(t, []runtime.Object{cb.UnstructuredTR(tr1, version), cb.UnstructuredTR(tr2, version)}, "foo")

	items, err := ListForAllTaskRuns(clients, "")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 0)
}

func TestListForAllTaskRuns_NoneFound(t *testing.T) {
	clients := seedClients(t, nil, "foo")

	items, err := ListForAllTaskRuns(clients, "foo")
	assert.NilError(t, err)
	assert.Equal(t, len(items), 0)
}
