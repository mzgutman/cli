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
	"sort"

	pipelinev1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
)

// labelWidth matches the story's output: "Produced by:  " and
// "Content Type: " both end at column 14.
const labelWidth = 14

// referrersHint returns the pointer line to the referrers command under
// the parent the user invoked ("pipelinerun" or "taskrun"); the referrers
// list itself is its own command.
func referrersHint(parentCmd string) string {
	return fmt.Sprintf("Referrers:  (use 'tkn %s artifact referrers' to list)", parentCmd)
}

// PrintDetails renders one Details block in the story's format. parentCmd
// is the parent resource command ("pipelinerun"/"taskrun") used in the
// referrers hint. The OCI manifest annotations section and the referrers
// attachment line land with the registry-fetch follow-up.
func PrintDetails(w io.Writer, parentCmd string, d *Details) error {
	printField(w, "Name:", d.Name)
	printField(w, "Type:", d.Type)
	if d.Task != "" {
		printField(w, "Produced by:", fmt.Sprintf("%s (TaskRun: %s)", d.Task, d.TaskRun))
	} else {
		printField(w, "Produced by:", "unknown")
	}
	printField(w, "Subject:", yesNo(d.Subject))
	printField(w, "Backend:", d.Backend)
	// Reference artifacts record no size in status — the platform never
	// sees their content — so "-" marks the absence (agreed with
	// product). Content artifacts always record a size: a zero there is
	// an anomaly and keeps printing "0 B" so it stays visible.
	if d.Backend == "reference" {
		printField(w, "Size:", "-")
	} else {
		printField(w, "Size:", humanSize(d.Size))
	}
	if d.MediaType != "" {
		printField(w, "Content Type:", d.MediaType)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Values:")
	for _, v := range d.Values {
		printValue(w, v)
	}

	if len(d.Annotations) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "OCI Manifest Annotations:")
		keys := make([]string, 0, len(d.Annotations))
		width := 0
		for k := range d.Annotations {
			keys = append(keys, k)
			if l := len(k) + 1; l > width {
				width = l
			}
		}
		sort.Strings(keys) // stable output for goldens
		for _, k := range keys {
			fmt.Fprintf(w, "  %-*s %s\n", width, k+":", d.Annotations[k])
		}
	}

	if len(d.Consumers) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Consumed by:")
		for _, c := range d.Consumers {
			fmt.Fprintf(w, "  - %s (input: %s)\n", c.Task, c.Input)
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, referrersHint(parentCmd))
	if d.AttachedTo != nil {
		if d.AttachedTo.URI != "" {
			fmt.Fprintf(w, "  Attached to: %s (%s)\n", d.AttachedTo.Name, d.AttachedTo.URI)
		} else {
			fmt.Fprintf(w, "  Attached to: %s\n", d.AttachedTo.Name)
		}
	}
	return nil
}

// PrintDetailsList renders the namespace fan-out: one block per match,
// each preceded by its PipelineRun so the output stays unambiguous.
// parentCmd is the parent resource command ("pipelinerun"/"taskrun") used
// in the referrers hint.
func PrintDetailsList(w io.Writer, parentCmd string, details []*Details) error {
	for i, d := range details {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "PipelineRun: %s\n", d.PipelineRun)
		if err := PrintDetails(w, parentCmd, d); err != nil {
			return err
		}
	}
	return nil
}

// printValue renders the URI/Digest/Location lines of one value. URI is
// only present for reference and OCI-stored artifacts; Location is the
// registry reference for OCI and the inline payload itself for inline.
func printValue(w io.Writer, v pipelinev1.ArtifactValue) {
	if v.Uri != "" {
		printField(w, "  URI:", v.Uri)
	}
	for _, line := range digestLines(v.Digest) {
		printField(w, "  Digest:", line)
	}
	location := ""
	switch {
	case v.Ref != nil && v.Ref.Location != "":
		location = v.Ref.Location
	case v.Inline != "":
		location = v.Inline
	}
	if location != "" {
		printField(w, "  Location:", location)
	}
}

// digestLines renders each recorded digest as "<algorithm>:<hex>",
// algorithms sorted so the output is stable.
func digestLines(digests map[pipelinev1.Algorithm]string) []string {
	if len(digests) == 0 {
		return nil
	}
	algos := make([]string, 0, len(digests))
	for algo := range digests {
		algos = append(algos, string(algo))
	}
	sort.Strings(algos)
	lines := make([]string, 0, len(algos))
	for _, algo := range algos {
		lines = append(lines, fmt.Sprintf("%s:%s", algo, digests[pipelinev1.Algorithm(algo)]))
	}
	return lines
}

func printField(w io.Writer, label, value string) {
	fmt.Fprintf(w, "%-*s%s\n", labelWidth, label, value)
}

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

// humanSize renders bytes with binary steps (the story's "113 KB" for a
// 113*1024-byte artifact).
func humanSize(size int64) string {
	switch {
	case size <= 0:
		return "0 B"
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(size) / 1024
	for _, u := range units {
		if v < 1024 || u == units[len(units)-1] {
			return fmt.Sprintf("%.0f %s", v, u)
		}
		v /= 1024
	}
	return fmt.Sprintf("%.0f PB", v/1024)
}
