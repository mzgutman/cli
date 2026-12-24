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
	"errors"
	"regexp"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	"github.com/tektoncd/cli/pkg/cli"
	cmd "github.com/tektoncd/cli/pkg/cmd"
	"github.com/tektoncd/cli/pkg/test"
	"k8s.io/client-go/rest"
)

// TestPipelineRunArtifactCommand verifies the bare `tkn pipelinerun
// artifact` view: the experimental warning, the command help, aliases, the
// registered subcommands with their one-line descriptions, and the flags.
// The parent alias `tkn pr artifact` renders the same view.
func TestPipelineRunArtifactCommand(t *testing.T) {
	p := &test.Params{}
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "pipelinerun", "artifact")
	assert.NilError(t, err)
	golden.Assert(t, out, "pipelinerun-artifact-command.golden")

	out, err = test.ExecuteCommand(root, "pr", "artifact")
	assert.NilError(t, err)
	golden.Assert(t, out, "pipelinerun-artifact-command.golden")
}

// TestTaskRunArtifactCommand verifies the taskrun mirror of the group
// view, including the `tkn tr artifact` parent alias.
func TestTaskRunArtifactCommand(t *testing.T) {
	p := &test.Params{}
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "taskrun", "artifact")
	assert.NilError(t, err)
	golden.Assert(t, out, "taskrun-artifact-command.golden")

	out, err = test.ExecuteCommand(root, "tr", "artifact")
	assert.NilError(t, err)
	golden.Assert(t, out, "taskrun-artifact-command.golden")
}

// TestRootHelpHasNoArtifactCommand is the design guard for the command
// placement: artifact is a subcommand of pipelinerun/taskrun, so it must
// NOT appear in the root help. An explicit "--help" arg keeps cobra from
// falling back to os.Args[1:] (the go test binary's own flags).
func TestRootHelpHasNoArtifactCommand(t *testing.T) {
	p := &test.Params{}
	root := cmd.Root(p)

	out, err := test.ExecuteCommand(root, "--help")
	assert.NilError(t, err)
	// A command row is "  artifact*  <short>"; "artifacthub" in the hub
	// row must not trip the guard, so anchor to the row's start.
	artifactRow := regexp.MustCompile(`(?m)^  artifact\*? `)
	assert.Assert(t, !artifactRow.MatchString(out),
		"the artifact command must not appear in the root help:\n%s", out)
}

// failingParams wraps test.Params with a Clients() that always fails, so
// tests can exercise commands that must not require a cluster connection.
type failingParams struct {
	*test.Params
}

func (p *failingParams) Clients(_ ...*rest.Config) (*cli.Clients, error) {
	return nil, errors.New("kubernetes client initialization failed")
}

// TestArtifactCommandsWithoutKubernetesClients is a regression test: the
// artifact group and its not-yet-implemented subcommands are help-only
// stubs, so they must not require client initialization — `tkn pipelinerun
// artifact` prints its help even on a machine without a kubeconfig (the
// "kubernetes": "false" annotation skips the pre-run's p.Clients() call,
// mirroring the bundle precedent). describe is implemented and therefore
// NOT in this list: it initializes clients (see describe_test.go).
func TestArtifactCommandsWithoutKubernetesClients(t *testing.T) {
	p := &failingParams{Params: &test.Params{}}
	root := cmd.Root(p)

	for _, parent := range []string{"pipelinerun", "taskrun"} {
		out, err := test.ExecuteCommand(root, parent, "artifact")
		assert.NilError(t, err)
		golden.Assert(t, out, parent+"-artifact-command.golden")
	}

	stubs := [][]string{
		{"pipelinerun", "artifact", "list"},
		{"pipelinerun", "artifact", "download"},
		{"pipelinerun", "artifact", "tree"},
		{"pipelinerun", "artifact", "referrers"},
		{"taskrun", "artifact", "list"},
		{"taskrun", "artifact", "download"},
		{"taskrun", "artifact", "tree"},
		{"taskrun", "artifact", "referrers"},
	}
	for _, args := range stubs {
		out, err := test.ExecuteCommand(root, args...)
		assert.NilError(t, err)
		assert.Assert(t, strings.Contains(out, "Usage:"),
			"stub %v did not print help: %q", args, out)
	}
}
