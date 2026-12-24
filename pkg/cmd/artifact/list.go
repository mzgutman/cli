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
	"io"
	"text/tabwriter"
	"text/template"

	"github.com/spf13/cobra"
	"github.com/tektoncd/cli/pkg/artifact"
	"github.com/tektoncd/cli/pkg/cli"
	"github.com/tektoncd/cli/pkg/exitcode"
	"github.com/tektoncd/cli/pkg/formatted"
)

const listTemplate = `{{- $items := .Items -}}{{- if eq (len $items) 0 -}}
No artifacts found
{{ else -}}
{{- if not $.NoHeaders -}}
{{- if $.ShowNamespace }}NAMESPACE	{{ end -}}
{{- if $.ShowRun }}{{ $.RunHeader }}	{{ end -}}
NAME	TYPE	SIZE	SUBJECT	TASK{{- if $.Wide }}	MEDIA TYPE{{ end }}	LOCATION
{{ end -}}
{{- range $_, $item := $items -}}
{{- if $.ShowNamespace }}{{ $item.Namespace }}	{{ end -}}
{{- if $.ShowRun }}{{ formatRun $item }}	{{ end -}}
{{ $item.Name }}	{{ $item.Type }}	{{ formatSize $item.SizeBytes }}	{{ formatSubject $item.Subject }}	{{ $item.Task }}{{- if $.Wide }}	{{ formatMediaType $item.MediaType }}{{ end }}	{{ formatDash $item.Location }}
{{ end -}}
{{- end -}}
`

// outputWide is the --output value that prints the table with its extra
// MEDIA TYPE column, mirroring kubectl's "-o wide".
const outputWide = "wide"

// listOptions holds the resolved command-line inputs of list.
type listOptions struct {
	params        cli.Params
	runName       string
	artifactType  string
	noHeaders     bool
	output        string
	allNamespaces bool
}

// listCommand lists the artifacts recorded on the parent resource, or on
// every instance of it in a namespace.
//
// Selection mirrors describe: the parent group determines the scope flag
// (--pipelinerun under `tkn pipelinerun artifact`, --taskrun under
// `tkn taskrun artifact`). Without a scope, every PipelineRun/TaskRun of the
// namespace is listed.
func listCommand(p cli.Params, parent parent) *cobra.Command {
	scopeFlag := "--" + parent.path
	exampleRun := "build-and-test-pb4n4"
	if parent.path == "taskrun" {
		exampleRun = "build-and-test-pb4n4-build-image"
	}

	eg := fmt.Sprintf(`List all artifacts from a %[1]s:

    tkn %[2]s artifact list %[3]s %[4]s

Filter by type ('content' or 'reference'):

    tkn %[2]s artifact list %[3]s %[4]s --type content

List all artifacts for all %[1]ss in the current namespace:

    tkn %[2]s artifact list

List all artifacts for all %[1]ss in the given namespace:

    tkn %[2]s artifact list --namespace my-namespace

List all artifacts for all %[1]ss across every namespace:

    tkn %[2]s artifact list --all-namespaces
`, parent.resource, parent.path, scopeFlag, exampleRun)

	long := fmt.Sprintf(
		"List the artifacts recorded on a %s, or on every %s in a namespace.",
		parent.resource, parent.resource)

	opts := &listOptions{params: p}
	c := &cobra.Command{
		Use:          "list",
		Aliases:      []string{"ls"},
		Short:        "List artifacts from a " + parent.resource,
		Long:         long,
		Example:      eg,
		SilenceUsage: true,
		Annotations: map[string]string{
			"commandType":  "main",
			"experimental": "",
			// No "kubernetes": "false": list reads cluster state, so the
			// pre-run must initialize the clients.
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.run(cmd, parent)
		},
	}

	switch parent.path {
	case "pipelinerun":
		c.Flags().StringVar(&opts.runName, "pipelinerun", "", "List artifacts produced by this PipelineRun")
	case "taskrun":
		c.Flags().StringVar(&opts.runName, "taskrun", "", "List artifacts produced by this TaskRun")
	}
	c.Flags().StringVar(&opts.artifactType, "type", "", "Filter by artifact type. One of: content|reference")
	c.Flags().BoolVar(&opts.noHeaders, "no-headers", false, "do not print column headers with output (default print column headers with output)")
	c.Flags().StringVarP(&opts.output, "output", "o", "", "Output format. One of: json|ndjson|wide")
	c.Flags().BoolVarP(&opts.allNamespaces, "all-namespaces", "A", false, "search the "+parent.resource+" across all namespaces")

	return c
}

func (o *listOptions) run(cmd *cobra.Command, parent parent) error {
	if o.artifactType != "" && o.artifactType != artifact.TypeContent && o.artifactType != artifact.TypeReference {
		return exitcode.New(exitcode.InvalidInput, "invalid --type %q: must be %q or %q", o.artifactType, artifact.TypeContent, artifact.TypeReference)
	}

	cs, err := o.params.Clients()
	if err != nil {
		return err
	}

	ns := o.params.Namespace()
	if o.allNamespaces {
		ns = ""
	}

	listAll := o.runName == ""
	isPipelineRun := parent.path == "pipelinerun"

	var items []artifact.Item
	switch {
	case listAll && isPipelineRun:
		items, err = artifact.ListForAllPipelineRuns(cs, ns)
	case listAll:
		items, err = artifact.ListForAllTaskRuns(cs, ns)
	case isPipelineRun:
		items, err = artifact.ListForPipelineRun(cs, o.runName, ns)
	default:
		items, err = artifact.ListForTaskRun(cs, o.runName, ns)
	}
	if err != nil {
		return err
	}
	items = artifact.FilterByType(items, o.artifactType)

	out := cmd.OutOrStdout()
	switch formatted.NormalizeOutput(o.output) {
	case "":
		return printTable(out, items, o.noHeaders, listAll, listAll && o.allNamespaces, isPipelineRun, false)
	case outputWide:
		return printTable(out, items, o.noHeaders, listAll, listAll && o.allNamespaces, isPipelineRun, true)
	case formatted.OutputNDJSON:
		return formatted.PrintNDJSON(out, items)
	case formatted.OutputJSON:
		return formatted.PrintStructuredOutput(out, formatted.OutputJSON, items)
	default:
		return exitcode.New(exitcode.InvalidInput, "invalid --output %q: must be json, ndjson, or wide", o.output)
	}
}

func printTable(out io.Writer, items []artifact.Item, noHeaders, showRun, showNamespace, isPipelineRun, wide bool) error {
	runHeader := "TASKRUN"
	if isPipelineRun {
		runHeader = "PIPELINERUN"
	}
	formatRun := func(item artifact.Item) string {
		if isPipelineRun {
			return item.PipelineRun
		}
		return item.TaskRun
	}

	funcMap := template.FuncMap{
		"formatSubject":   formatSubject,
		"formatSize":      formatted.ByteSize,
		"formatMediaType": formatDash,
		"formatDash":      formatDash,
		"formatRun":       formatRun,
	}

	w := tabwriter.NewWriter(out, 0, 5, 3, ' ', tabwriter.TabIndent)
	t := template.Must(template.New("List Artifacts").Funcs(funcMap).Parse(listTemplate))

	data := struct {
		Items         []artifact.Item
		NoHeaders     bool
		ShowRun       bool
		ShowNamespace bool
		RunHeader     string
		Wide          bool
	}{Items: items, NoHeaders: noHeaders, ShowRun: showRun, ShowNamespace: showNamespace, RunHeader: runHeader, Wide: wide}

	if err := t.Execute(w, data); err != nil {
		return err
	}
	return w.Flush()
}

func formatSubject(subject bool) string {
	if subject {
		return "✓"
	}
	return "-"
}

func formatDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
