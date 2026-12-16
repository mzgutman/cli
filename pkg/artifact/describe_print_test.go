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
	"bytes"
	"testing"
	"time"

	"gotest.tools/v3/golden"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestPrintDetailsInline(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "source")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}

	var buf bytes.Buffer
	if err := PrintDetails(&buf, d); err != nil {
		t.Fatalf("print: %v", err)
	}
	golden.Assert(t, buf.String(), "describe-inline.golden")
}

func TestPrintDetailsOCI(t *testing.T) {
	p := seed(t, buildAndTest("build-and-test-pb4n4"))
	clis, _ := p.Clients()

	d, err := DescribePipelineRun(clis, "ns", "build-and-test-pb4n4", "image")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}

	var buf bytes.Buffer
	if err := PrintDetails(&buf, d); err != nil {
		t.Fatalf("print: %v", err)
	}
	golden.Assert(t, buf.String(), "describe-oci.golden")
}

// TestPrintDetailsList renders the namespace fan-out: PipelineRun headers
// separate the blocks so multi-run output stays unambiguous.
func TestPrintDetailsList(t *testing.T) {
	data := buildAndTest("build-and-test-pb4n4")

	newer := buildAndTest("pr-newer")
	// the newer run is newer (buildAndTest gives every run the same
	// timestamp, so the name alone would not be enough to order by)
	newer.PipelineRuns[0].CreationTimestamp = metav1.Time{Time: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
	data.PipelineRuns = append(data.PipelineRuns, newer.PipelineRuns...)
	data.TaskRuns = append(data.TaskRuns, newer.TaskRuns...)

	p := seed(t, data)
	clis, _ := p.Clients()

	details, err := DescribeNamespace(clis, "ns", "source")
	if err != nil {
		t.Fatalf("fan-out: %v", err)
	}

	var buf bytes.Buffer
	if err := PrintDetailsList(&buf, details); err != nil {
		t.Fatalf("print: %v", err)
	}
	golden.Assert(t, buf.String(), "describe-fanout.golden")
}
