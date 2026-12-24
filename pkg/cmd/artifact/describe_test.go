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
	"strings"
	"testing"
	"time"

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
	"k8s.io/apimachinery/pkg/runtime"
)

// describeFixture builds the standard describe command fixture: a
// completed PipelineRun producing one inline "source" artifact, consumed
// by build-image. The TaskRun also carries a recorded input so both
// consumer sources are exercised.
func describeFixture(prName string, created time.Time) pipelinetest.Data {
	const sha = "02e1e53cb18fea19698bdc6c2cd4381bb0b1a046"
	inlineValue := v1.ArtifactValue{Digest: map[v1.Algorithm]string{"sha256": sha}, Inline: "H4sIAAAA...", Size: 134}

	return pipelinetest.Data{
		Namespaces: []*corev1.Namespace{{ObjectMeta: metav1.ObjectMeta{Name: "ns"}}},
		PipelineRuns: []*v1.PipelineRun{{
			ObjectMeta: metav1.ObjectMeta{Name: prName, Namespace: "ns",
				CreationTimestamp: metav1.Time{Time: created}},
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
					{Name: prName + "-git-clone", PipelineTaskName: "git-clone", Kind: "TaskRun"},
					{Name: prName + "-build-image", PipelineTaskName: "build-image", Kind: "TaskRun"},
				},
				Artifacts: &v1.PipelineRunArtifacts{
					Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{inlineValue}}},
				},
			}},
		}},
		TaskRuns: []*v1.TaskRun{
			{
				ObjectMeta: metav1.ObjectMeta{Name: prName + "-git-clone", Namespace: "ns",
					Labels: map[string]string{"tekton.dev/pipelineRun": prName, "tekton.dev/pipelineTask": "git-clone"}},
				Status: v1.TaskRunStatus{TaskRunStatusFields: v1.TaskRunStatusFields{
					Artifacts: &v1.Artifacts{Outputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{inlineValue}}}},
				}},
			},
			{
				ObjectMeta: metav1.ObjectMeta{Name: prName + "-build-image", Namespace: "ns",
					Labels: map[string]string{"tekton.dev/pipelineRun": prName, "tekton.dev/pipelineTask": "build-image"}},
				Status: v1.TaskRunStatus{TaskRunStatusFields: v1.TaskRunStatusFields{
					Artifacts: &v1.Artifacts{Inputs: []v1.Artifact{{Name: "source", Values: []v1.ArtifactValue{inlineValue}}}},
				}},
			},
		},
	}
}

// seedDescribe seeds the fixture data into the informer and dynamic
// clients the command walks, returning ready-to-use test params.
func seedDescribe(t *testing.T, data pipelinetest.Data) *test.Params {
	t.Helper()

	tdc := testDynamic.Options{}
	objs := []runtime.Object{}
	for _, pr := range data.PipelineRuns {
		objs = append(objs, cb.UnstructuredPR(pr, "v1"))
	}
	for _, tr := range data.TaskRuns {
		objs = append(objs, cb.UnstructuredTR(tr, "v1"))
	}
	dynamic, err := tdc.Client(objs...)
	assert.NilError(t, err)
	cs, _ := test.SeedTestData(t, data)
	cs.Pipeline.Resources = cb.APIResourceList("v1", []string{"pipelinerun", "taskrun", "task"})
	return &test.Params{Tekton: cs.Pipeline, Kube: cs.Kube, Dynamic: dynamic}
}

// TestPipelineRunArtifactDescribeHelp verifies the rendered help of the
// pipelinerun variant: the description, the selection model and the
// examples from the story.
func TestPipelineRunArtifactDescribeHelp(t *testing.T) {
	p := &test.Params{}
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "describe", "--help")
	assert.NilError(t, err)
	golden.Assert(t, out, "pipelinerun-artifact-describe-help.golden")
}

// TestTaskRunArtifactDescribeHelp verifies the taskrun mirror of the
// describe help: the --taskrun scope flag and taskrun example paths.
func TestTaskRunArtifactDescribeHelp(t *testing.T) {
	p := &test.Params{}
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact", "describe", "--help")
	assert.NilError(t, err)
	golden.Assert(t, out, "taskrun-artifact-describe-help.golden")
}

// TestArtifactDescribeRequiresClients is a regression test: describe reads
// cluster state, so it must initialize clients in the pre-run — i.e. the
// "kubernetes": "false" annotation must stay OFF this command. With failing
// clients the invocation errors instead of printing help.
func TestArtifactDescribeRequiresClients(t *testing.T) {
	p := &failingParams{Params: &test.Params{}}
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "describe", "source")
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
	_, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "describe")
	assert.ErrorContains(t, err, "accepts one artifact name")

	// the scope flag of the other parent is not registered
	_, err = test.ExecuteCommand(root, "taskrun", "artifact", "describe", "source",
		"--pipelinerun", "pr")
	assert.ErrorContains(t, err, "unknown flag")
}

// TestArtifactDescribePipelineRun is the end-to-end command test for the
// --pipelinerun scope: a seeded PipelineRun with one inline content
// artifact (produced by git-clone, consumed by build-image) renders the
// story's output.
func TestArtifactDescribePipelineRun(t *testing.T) {
	p := seedDescribe(t, describeFixture("build-and-test-pb4n4", time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)))
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "describe", "source",
		"--pipelinerun", "build-and-test-pb4n4", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "describe-pipelinerun.golden")
}

// TestArtifactDescribeTaskRun is the end-to-end command test for the
// --taskrun scope: the producer TaskRun resolves the artifact and the
// parent PipelineRun contributes the consumer.
func TestArtifactDescribeTaskRun(t *testing.T) {
	p := seedDescribe(t, describeFixture("build-and-test-pb4n4", time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)))
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact", "describe", "source",
		"--taskrun", "build-and-test-pb4n4-git-clone", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "describe-taskrun.golden")
}

// TestArtifactDescribeFanOut is the end-to-end command test for the
// unscoped lookup: two PipelineRuns produce the same artifact name, the
// fan-out renders one block per run — newest first, each preceded by its
// PipelineRun header.
func TestArtifactDescribeFanOut(t *testing.T) {
	data := describeFixture("build-and-test-pb4n4", time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
	newer := describeFixture("pr-newer", time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC))
	data.PipelineRuns = append(data.PipelineRuns, newer.PipelineRuns...)
	data.TaskRuns = append(data.TaskRuns, newer.TaskRuns...)

	p := seedDescribe(t, data)
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "describe", "source", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "describe-fanout-command.golden")
}

// TestArtifactDescribeNotFound pins the error path: a miss reports the
// artifact and run names with the resolvable names, and SilenceUsage
// keeps the usage dump out of the output.
func TestArtifactDescribeNotFound(t *testing.T) {
	p := seedDescribe(t, describeFixture("build-and-test-pb4n4", time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)))
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "describe", "src",
		"--pipelinerun", "build-and-test-pb4n4", "-n", "ns")
	assert.ErrorContains(t, err, `failed to find artifact "src" in pipelinerun "build-and-test-pb4n4"`)
	assert.ErrorContains(t, err, "available artifacts: source")
	assert.Assert(t, !strings.Contains(out, "Usage:"), "usage dump must stay silenced on lookup errors")
}
