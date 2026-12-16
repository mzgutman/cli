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

// TestArtifactDescribeNotImplemented pins the staged rollout: the command
// surface is final, the assembly lands with the follow-up commits. Update
// this test when the renderer lands.
func TestArtifactDescribeNotImplemented(t *testing.T) {
	p := &test.Params{}
	root := cmd.Root(p)

	_, err := test.ExecuteCommand(root, "artifact", "describe", "source",
		"--pipelinerun", "build-and-test-pb4n4")
	assert.ErrorContains(t, err, "not implemented")
}
