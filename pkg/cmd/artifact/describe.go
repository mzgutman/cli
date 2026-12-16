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
// Selection is explicit: an artifact name plus an optional scope,
// --pipelinerun or --taskrun (mutually exclusive). Without a scope the
// command describes every artifact with that name across the PipelineRuns
// of the namespace — names such as "source" or "test-results" are
// conventional and normally unique per run.
func describeCommand(p cli.Params) *cobra.Command {
	eg := `Describe the source artifact of a PipelineRun:

    tkn artifact describe source --pipelinerun build-and-test-pb4n4

Describe an inline artifact:

    tkn artifact describe test-results --pipelinerun build-and-test-pb4n4

Describe every artifact named source in a namespace:

    tkn artifact describe source -n my-namespace
`
	opts := &describeOptions{params: p}
	c := &cobra.Command{
		Use:     "describe",
		Aliases: []string{"desc"},
		Short:   "Get the details of one artifact",
		Long: "Get the details of one artifact: name, type, producer, " +
			"backend, values, consumers and referrers, for both the OCI and " +
			"the inline storage backend.\n\n" +
			"The artifact is selected by name. The scope is optional: " +
			"--pipelinerun or --taskrun narrow the lookup to one run; " +
			"without a scope every PipelineRun of the namespace that " +
			"produced an artifact with that name is described.",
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
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return fmt.Errorf(
					"accepts one artifact name, e.g. 'tkn artifact describe source --pipelinerun build-and-test-pb4n4'")
			}
			opts.name = args[0]
			if opts.pipelineRunName != "" && opts.taskRunName != "" {
				return fmt.Errorf("--pipelinerun and --taskrun are mutually exclusive")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.run(cmd)
		},
	}
	c.Flags().StringVar(&opts.pipelineRunName, "pipelinerun", "",
		"describe the artifact of this PipelineRun")
	c.Flags().StringVar(&opts.taskRunName, "taskrun", "",
		"describe the artifact of this TaskRun")
	return c
}

// run assembles and prints the artifact details: the scope flags pick
// the assembly mode (one PipelineRun, one TaskRun, or the namespace
// fan-out) and the renderer prints the blocks.
func (o *describeOptions) run(cmd *cobra.Command) error {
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
		return artifact.PrintDetails(out, d)
	case o.taskRunName != "":
		d, err := artifact.DescribeTaskRun(clis, ns, o.taskRunName, o.name)
		if err != nil {
			return err
		}
		return artifact.PrintDetails(out, d)
	default:
		details, err := artifact.DescribeNamespace(clis, ns, o.name)
		if err != nil {
			return err
		}
		return artifact.PrintDetailsList(out, details)
	}
}
