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
	"github.com/spf13/cobra"
	"github.com/tektoncd/cli/pkg/cli"
	"github.com/tektoncd/cli/pkg/cli/prerun"
	"github.com/tektoncd/cli/pkg/flags"
)

// parent describes the resource command that owns the artifact group. The
// help wording and the run-scoping flag differ between the pipelinerun and
// taskrun parents; everything else is shared between the two mirrors.
type parent struct {
	// resource is the human-readable resource name used in help text
	// ("PipelineRun" / "TaskRun").
	resource string
	// path is the parent command name ("pipelinerun" / "taskrun"); it
	// prefixes the usage examples and names the describe scope flag.
	path string
}

var (
	pipelineRunParent = parent{resource: "PipelineRun", path: "pipelinerun"}
	taskRunParent     = parent{resource: "TaskRun", path: "taskrun"}
)

// PipelineRunCommand returns the `artifact` command group registered under
// `tkn pipelinerun` (TEP-0192/0193). It is an experimental command: bare
// invocation prints the group help (the root command tree's
// reconfigureCmdWithSubcmd wiring turns it into a runnable command whose
// zero-arg behavior is its help), and every execution prints the
// experimental warning first. The existing parent aliases apply, so
// `tkn pr artifact ...` also works.
//
// The subcommands are registered as minimal stubs carrying their one-line
// descriptions; their implementation lands with their own stories — except
// describe, which is implemented (SRVKP-15984) and initializes clients.
func PipelineRunCommand(p cli.Params) *cobra.Command {
	return command(p, pipelineRunParent)
}

// TaskRunCommand returns the `artifact` command group registered under
// `tkn taskrun`. The taskrun mirror is identical with the wording "for a
// TaskRun" and the --taskrun scoping flag.
func TaskRunCommand(p cli.Params) *cobra.Command {
	return command(p, taskRunParent)
}

// command assembles the artifact group for one parent resource.
func command(p cli.Params, parent parent) *cobra.Command {
	short := "Manage Tekton Artifacts for a " + parent.resource
	cmd := &cobra.Command{
		Use:     "artifact",
		Aliases: []string{"artifacts"},
		Short:   short,
		Long:    short,
		// "kubernetes": "false" skips the kubeconfig/client initialization
		// in the pre-run: the group and its not-yet-implemented subcommands
		// are help-only stubs, so `tkn pipelinerun artifact` must print help
		// on machines without a cluster (mirrors the bundle precedent). Each
		// subcommand drops the annotation in the PR that implements it
		// against the cluster.
		Annotations: map[string]string{
			"commandType":  "main",
			"experimental": "",
			"kubernetes":   "false",
		},
		PersistentPreRunE: prerun.PersistentPreRunE(p),
	}

	flags.AddTektonOptions(cmd)
	_ = cmd.PersistentFlags().MarkHidden("context")
	_ = cmd.PersistentFlags().MarkHidden("kubeconfig")
	_ = cmd.PersistentFlags().MarkHidden("namespace")
	cmd.AddCommand(
		listCommand(p, parent),
		describeCommand(p, parent),
		downloadCommand(),
		treeCommand(),
		referrersCommand(),
	)
	return cmd
}
