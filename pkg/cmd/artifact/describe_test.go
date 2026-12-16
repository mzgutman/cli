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

package artifact_test

import (
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	"github.com/tektoncd/cli/pkg/cmd"
	"github.com/tektoncd/cli/pkg/test"
	cb "github.com/tektoncd/cli/pkg/test/builder"
	testDynamic "github.com/tektoncd/cli/pkg/test/dynamic"
	v1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
	pipelinetest "github.com/tektoncd/pipeline/test"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestArtifactDescribeHelp verifies the rendered help: the description,
// the selection model and the examples from the story.
func TestArtifactDescribeHelp(t *testing.T) {
	p := &test.Params{}
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "artifact", "describe", "--help")
	assert.NilError(t, err)
	golden.Assert(t, out, "describe-command.golden")
}

// TestArtifactDescribeRequiresClients is a regression test: describe reads
// cluster state, so it must initialize clients in the pre-run — i.e. the
// "kubernetes": "false" annotation must stay OFF this command. With failing
// clients the invocation errors instead of printing help.
func TestArtifactDescribeRequiresClients(t *testing.T) {
	p := &failingParams{Params: &test.Params{}}
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "artifact", "describe", "source")
	assert.ErrorContains(t, err, "kubernetes client initialization failed")
}

// TestArtifactDescribeValidation verifies the argument and flag validation
// fires before the pre-run's client initialization: usage errors must be
// reported on machines without a kubeconfig too (Args runs before the
// persistent pre-run).
func TestArtifactDescribeValidation(t *testing.T) {
	p := &failingParams{Params: &test.Params{}}
	root := cmd.Root(p)

	// no artifact name
	_, err := test.ExecuteCommand(root, "artifact", "describe")
	assert.ErrorContains(t, err, "accepts one artifact name")

	// conflicting scopes
	_, err = test.ExecuteCommand(root, "artifact", "describe", "source",
		"--pipelinerun", "pr", "--taskrun", "tr")
	assert.ErrorContains(t, err, "mutually exclusive")
}

// TestArtifactDescribePipelineRun is the end-to-end command test: a seeded
// PipelineRun with one inline content artifact (produced by git-clone,
// consumed by build-image) renders the story's output.
func TestArtifactDescribePipelineRun(t *testing.T) {
	const sha = "02e1e53cb18fea19698bdc6c2cd4381bb0b1a046"

	data := pipelinetest.Data{
		Namespaces: []*corev1.Namespace{{ObjectMeta: metav1.ObjectMeta{Name: "ns"}}},
		PipelineRuns: []*v1.PipelineRun{{
			ObjectMeta: metav1.ObjectMeta{Name: "build-and-test-pb4n4", Namespace: "ns"},
			Status: v1.PipelineRunStatus{PipelineRunStatusFields: v1.PipelineRunStatusFields{
				PipelineSpec: &v1.PipelineSpec{
					Tasks: []v1.PipelineTask{{
						Name: "git-clone",
						TaskSpec: &v1.EmbeddedTask{TaskSpec: v1.TaskSpec{
							Artifacts: &v1.ArtifactDeclarations{
								Outputs: []v1.ArtifactDeclaration{{Name: "source", Type: v1.ArtifactTypeContent, MediaType: "text/plain"}},
							},
						}},
					}},
				},
				ChildReferences: []v1.ChildStatusReference{
					{Name: "build-and-test-pb4n4-git-clone", PipelineTaskName: "git-clone", Kind: "TaskRun"},
					{Name: "build-and-test-pb4n4-build-image", PipelineTaskName: "build-image", Kind: "TaskRun"},
				},
				Artifacts: &v1.PipelineRunArtifacts{
					Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{
						Digest: map[v1.Algorithm]string{"sha256": sha},
						Inline: "H4sIAAAA...",
						Size:   134,
					}}}},
				},
			}},
		}},
		TaskRuns: []*v1.TaskRun{
			{
				ObjectMeta: metav1.ObjectMeta{Name: "build-and-test-pb4n4-git-clone", Namespace: "ns",
					Labels: map[string]string{"tekton.dev/pipelineRun": "build-and-test-pb4n4", "tekton.dev/pipelineTask": "git-clone"}},
				Status: v1.TaskRunStatus{TaskRunStatusFields: v1.TaskRunStatusFields{
					Artifacts: &v1.Artifacts{Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{
						Digest: map[v1.Algorithm]string{"sha256": sha},
						Inline: "H4sIAAAA...",
						Size:   134,
					}}}}},
				}},
			},
			{
				ObjectMeta: metav1.ObjectMeta{Name: "build-and-test-pb4n4-build-image", Namespace: "ns",
					Labels: map[string]string{"tekton.dev/pipelineRun": "build-and-test-pb4n4", "tekton.dev/pipelineTask": "build-image"}},
				Status: v1.TaskRunStatus{TaskRunStatusFields: v1.TaskRunStatusFields{
					Artifacts: &v1.Artifacts{Inputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{{
						Digest: map[v1.Algorithm]string{"sha256": sha},
						Inline: "H4sIAAAA...",
						Size:   134,
					}}}}},
				}},
			},
		},
	}
	// the dynamic client (what the assembly walks) needs unstructured
	// copies of every object in addition to the informer data
	tdc := testDynamic.Options{}
	dynamic, err := tdc.Client(
		cb.UnstructuredPR(data.PipelineRuns[0], "v1"),
		cb.UnstructuredTR(data.TaskRuns[0], "v1"),
		cb.UnstructuredTR(data.TaskRuns[1], "v1"),
	)
	assert.NilError(t, err)
	cs, _ := test.SeedTestData(t, data)
	cs.Pipeline.Resources = cb.APIResourceList("v1", []string{"pipelinerun", "taskrun", "task"})
	p := &test.Params{Tekton: cs.Pipeline, Kube: cs.Kube, Dynamic: dynamic}

	root := cmd.Root(p)
	out, err := test.ExecuteCommand(root, "artifact", "describe", "source",
		"--pipelinerun", "build-and-test-pb4n4", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "describe-pipelinerun.golden")
}
