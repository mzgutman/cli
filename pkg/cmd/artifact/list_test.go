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
	"fmt"
	"strings"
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
	"k8s.io/apimachinery/pkg/runtime"
)

func listGitCloneTaskRun() *v1.TaskRun {
	return &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "build-and-test-pb4n4-git-clone", Namespace: "ns"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{
						{
							Name:   "source",
							Values: []v1.ArtifactValue{{Size: 113 * 1024, Ref: &v1.ArtifactStorageRef{ContentType: "application/json", Location: "oci://registry.local/source@sha256:def456"}}},
						},
					},
				},
			},
		},
	}
}

func listBuildImageTaskRun() *v1.TaskRun {
	return &v1.TaskRun{
		ObjectMeta: metav1.ObjectMeta{Name: "build-and-test-pb4n4-build-image", Namespace: "ns"},
		Status: v1.TaskRunStatus{
			TaskRunStatusFields: v1.TaskRunStatusFields{
				TaskSpec: &v1.TaskSpec{
					Artifacts: &v1.ArtifactDeclarations{
						Outputs: []v1.ArtifactDeclaration{
							{Name: "built-image", Type: v1.ArtifactTypeReference, Subject: true},
							{Name: "images", Type: v1.ArtifactTypeContent, MediaType: "application/json"},
						},
					},
				},
				Artifacts: &v1.Artifacts{
					Outputs: []v1.Artifact{
						{
							Name:    "built-image",
							Subject: true,
							Values: []v1.ArtifactValue{{
								Digest: map[v1.Algorithm]string{"sha256": "abc123"},
								Uri:    "gcr.io/foo/bar@sha256:abc123",
							}},
						},
						{
							Name:   "images",
							Values: []v1.ArtifactValue{{Size: 256, Ref: &v1.ArtifactStorageRef{ContentType: "application/json"}}},
						},
					},
				},
			},
		},
	}
}

func listBuildAndTestPipelineRun() *v1.PipelineRun {
	return &v1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: "build-and-test-pb4n4", Namespace: "ns"},
		Status: v1.PipelineRunStatus{
			PipelineRunStatusFields: v1.PipelineRunStatusFields{
				ChildReferences: []v1.ChildStatusReference{
					{TypeMeta: runtime.TypeMeta{Kind: "TaskRun"}, Name: "build-and-test-pb4n4-git-clone", PipelineTaskName: "git-clone"},
					{TypeMeta: runtime.TypeMeta{Kind: "TaskRun"}, Name: "build-and-test-pb4n4-build-image", PipelineTaskName: "build-image"},
				},
			},
		},
	}
}

// seedList seeds the fixture data into the dynamic client the list command
// walks, returning ready-to-use test params, mirroring seedDescribe.
func seedList(t *testing.T, prs []*v1.PipelineRun, trs []*v1.TaskRun) *test.Params {
	t.Helper()

	cs, _ := test.SeedTestData(t, pipelinetest.Data{Namespaces: []*corev1.Namespace{{ObjectMeta: metav1.ObjectMeta{Name: "ns"}}}})
	cs.Pipeline.Resources = cb.APIResourceList("v1", []string{"pipelinerun", "taskrun"})

	var objs []runtime.Object
	for _, pr := range prs {
		objs = append(objs, cb.UnstructuredPR(pr, "v1"))
	}
	for _, tr := range trs {
		objs = append(objs, cb.UnstructuredTR(tr, "v1"))
	}
	tdc := testDynamic.Options{}
	dynamic, err := tdc.Client(objs...)
	assert.NilError(t, err)

	return &test.Params{Tekton: cs.Pipeline, Kube: cs.Kube, Dynamic: dynamic}
}

// TestArtifactListRequiresClients is a regression test: list reads cluster
// state, so it must initialize clients in the pre-run — i.e. the
// "kubernetes": "false" annotation must stay OFF this command.
func TestArtifactListRequiresClients(t *testing.T) {
	p := &failingParams{Params: &test.Params{}}
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list")
	assert.ErrorContains(t, err, "kubernetes client initialization failed")

	_, err = test.ExecuteCommand(root, "taskrun", "artifact", "list")
	assert.ErrorContains(t, err, "kubernetes client initialization failed")
}

func TestArtifactList_PipelineRunTable(t *testing.T) {
	p := seedList(t, []*v1.PipelineRun{listBuildAndTestPipelineRun()}, []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "--pipelinerun", "build-and-test-pb4n4", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-pipelinerun-table.golden")
}

func TestArtifactList_TaskRunTable(t *testing.T) {
	p := seedList(t, nil, []*v1.TaskRun{listGitCloneTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "--taskrun", "build-and-test-pb4n4-git-clone", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-taskrun-table.golden")
}

func TestArtifactList_OutputWide(t *testing.T) {
	p := seedList(t, []*v1.PipelineRun{listBuildAndTestPipelineRun()}, []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "--pipelinerun", "build-and-test-pb4n4", "-o", "wide", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-pipelinerun-output-wide.golden")
}

func TestArtifactList_LsAlias(t *testing.T) {
	p := seedList(t, nil, []*v1.TaskRun{listGitCloneTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact", "ls", "--taskrun", "build-and-test-pb4n4-git-clone", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-taskrun-table.golden")
}

func TestArtifactList_FilterByType(t *testing.T) {
	p := seedList(t, []*v1.PipelineRun{listBuildAndTestPipelineRun()}, []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "--pipelinerun", "build-and-test-pb4n4", "--type", "reference", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-pipelinerun-type-reference.golden")
}

func TestArtifactList_NoHeaders(t *testing.T) {
	p := seedList(t, nil, []*v1.TaskRun{listGitCloneTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "--taskrun", "build-and-test-pb4n4-git-clone", "--no-headers", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-taskrun-no-headers.golden")
}

func TestArtifactList_OutputJSON(t *testing.T) {
	p := seedList(t, []*v1.PipelineRun{listBuildAndTestPipelineRun()}, []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "--pipelinerun", "build-and-test-pb4n4", "-o", "json", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-pipelinerun-output-json.golden")
}

func TestArtifactList_OutputNDJSON(t *testing.T) {
	p := seedList(t, []*v1.PipelineRun{listBuildAndTestPipelineRun()}, []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "--pipelinerun", "build-and-test-pb4n4", "-o", "ndjson", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-pipelinerun-output-ndjson.golden")

	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	lines = lines[1:] // drop the leading experimental-command warning line
	assert.Equal(t, len(lines), 3)
	for _, line := range lines {
		assert.Assert(t, strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}"), line)
	}
}

func TestArtifactList_NoArtifactsFound(t *testing.T) {
	tr := &v1.TaskRun{ObjectMeta: metav1.ObjectMeta{Name: "empty", Namespace: "ns"}}
	p := seedList(t, nil, []*v1.TaskRun{tr})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "--taskrun", "empty", "-n", "ns")
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(out, "No artifacts found\n"), out)
}

func TestArtifactList_DefaultsToAllPipelineRuns(t *testing.T) {
	p := seedList(t, []*v1.PipelineRun{listBuildAndTestPipelineRun()}, []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-all-pipelineruns-table.golden")
}

func TestArtifactList_DefaultsToAllTaskRuns(t *testing.T) {
	p := seedList(t, nil, []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()})
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "-n", "ns")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-all-taskruns-table.golden")
}

func TestArtifactList_InvalidType(t *testing.T) {
	p := seedList(t, nil, nil)
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "--taskrun", "foo", "--type", "bogus", "-n", "ns")
	assert.ErrorContains(t, err, `invalid --type "bogus"`)
}

func TestArtifactList_InvalidOutput(t *testing.T) {
	p := seedList(t, nil, []*v1.TaskRun{listGitCloneTaskRun()})
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "--taskrun", "build-and-test-pb4n4-git-clone", "-o", "yaml", "-n", "ns")
	assert.ErrorContains(t, err, `invalid --output "yaml"`)
}

func TestArtifactList_TaskRunNotFound(t *testing.T) {
	p := seedList(t, nil, nil)
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "--taskrun", "missing", "-n", "ns")
	assert.ErrorContains(t, err, fmt.Sprintf("failed to get TaskRun %q", "missing"))
}

func TestArtifactList_PipelineRunNotFound(t *testing.T) {
	p := seedList(t, nil, nil)
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "--pipelinerun", "missing", "-n", "ns")
	assert.ErrorContains(t, err, fmt.Sprintf("failed to get PipelineRun %q", "missing"))
}

func TestArtifactList_AllNamespaces_PipelineRun(t *testing.T) {
	pr := listBuildAndTestPipelineRun()
	trs := []*v1.TaskRun{listGitCloneTaskRun(), listBuildImageTaskRun()}
	p := seedList(t, []*v1.PipelineRun{pr}, trs)
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact", "list", "--pipelinerun", pr.Name, "-A")
	assert.NilError(t, err)
	golden.Assert(t, out, "list-pipelinerun-table.golden")
}

func TestArtifactList_AllNamespaces_NotFound(t *testing.T) {
	p := seedList(t, nil, nil)
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "taskrun", "artifact", "list", "--taskrun", "missing", "-A")
	assert.ErrorContains(t, err, `no TaskRun named "missing" found in any namespace`)
}
