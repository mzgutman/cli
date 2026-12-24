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

	"github.com/spf13/cobra"
	"github.com/tektoncd/cli/pkg/artifact"
	"github.com/tektoncd/cli/pkg/cli"
)

// describeOptions holds the resolved command-line inputs of describe.
type describeOptions struct {
	params          cli.Params
	name            string
	pipelineRunName string
	taskRunName     string
}

// describeCommand shows the details of one artifact.
//
// Selection is explicit: an artifact name plus an optional run scope. The
// parent group determines the scope flag: --pipelinerun under
// `tkn pipelinerun artifact`, --taskrun under `tkn taskrun artifact`.
// Without a scope the command describes every artifact with that name
// across the PipelineRuns of the namespace — names such as "source" or
// "test-results" are conventional and normally unique per run.
func describeCommand(p cli.Params, parent parent) *cobra.Command {
	scopeFlag := "--" + parent.path
	// Example run names: the pipelinerun examples scope to the PipelineRun,
	// the taskrun ones to its producer/consumer TaskRuns.
	sourceRun, resultsRun := "build-and-test-pb4n4", "build-and-test-pb4n4"
	if parent.path == "taskrun" {
		sourceRun, resultsRun = "build-and-test-pb4n4-git-clone", "build-and-test-pb4n4-run-tests"
	}
	eg := fmt.Sprintf(`Describe the source artifact of a %[1]s:

    tkn %[2]s artifact describe source %[3]s %[4]s

Describe an inline artifact:

    tkn %[2]s artifact describe test-results %[3]s %[5]s

Describe every artifact named source in a namespace:

    tkn %[2]s artifact describe source -n my-namespace
`, parent.resource, parent.path, scopeFlag, sourceRun, resultsRun)
	long := fmt.Sprintf(`Get the details of one artifact: name, type, producer, backend, values,
consumers and referrers, for both the OCI and the inline storage backend.

The artifact is selected by name. The scope is optional: %s narrows the
lookup to one %s; without it every PipelineRun of the namespace that
produced an artifact with that name is described.`, scopeFlag, parent.resource)

	opts := &describeOptions{params: p}
	c := &cobra.Command{
		Use:     "describe",
		Aliases: []string{"desc"},
		Short:   "Show details of a specific artifact",
		Long:    long,
		Example: eg,
		// Keep validation errors out of the usage dump; the errors are
		// self-explanatory.
		SilenceUsage: true,
		Annotations: map[string]string{
			"commandType":  "main",
			"experimental": "",
			// No "kubernetes": "false": describe reads cluster state, so
			// the pre-run must initialize the clients.
		},
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return fmt.Errorf(
					"accepts one artifact name, e.g. 'tkn %s artifact describe source %s %s'",
					parent.path, scopeFlag, sourceRun)
			}
			opts.name = args[0]
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.run(cmd, parent)
		},
	}
	switch parent.path {
	case "pipelinerun":
		c.Flags().StringVar(&opts.pipelineRunName, "pipelinerun", "",
			"describe the artifact of this PipelineRun")
	case "taskrun":
		c.Flags().StringVar(&opts.taskRunName, "taskrun", "",
			"describe the artifact of this TaskRun")
	}
	return c
}

// run assembles and prints the artifact details: the scope flags pick
// the assembly mode (one PipelineRun, one TaskRun, or the namespace
// fan-out) and the renderer prints the blocks. Only the parent's scope
// flag is registered, so at most one of the two fields is ever set; the
// parent names the invoked resource command for the referrers hint.
func (o *describeOptions) run(cmd *cobra.Command, parent parent) error {
	out := cmd.OutOrStdout()

	clis, err := o.params.Clients()
	if err != nil {
		return err
	}
	ns := o.params.Namespace()

	switch {
	case o.pipelineRunName != "":
		d, err := artifact.DescribePipelineRun(clis, ns, o.pipelineRunName, o.name)
		if err != nil {
			return err
		}
		return artifact.PrintDetails(out, parent.path, d)
	case o.taskRunName != "":
		d, err := artifact.DescribeTaskRun(clis, ns, o.taskRunName, o.name)
		if err != nil {
			return err
		}
		return artifact.PrintDetails(out, parent.path, d)
	default:
		details, err := artifact.DescribeNamespace(clis, ns, o.name)
		if err != nil {
			return err
		}
		return artifact.PrintDetailsList(out, parent.path, details)
	}
}
