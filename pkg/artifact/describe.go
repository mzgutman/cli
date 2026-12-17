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

// Package artifact assembles the artifact details behind
// `tkn artifact describe` from PipelineRun and TaskRun status.
package artifact

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/tektoncd/cli/pkg/actions"
	"github.com/tektoncd/cli/pkg/cli"
	pipelinev1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	pipelineRunGVR = schema.GroupVersionResource{Group: "tekton.dev", Resource: "pipelineruns"}
	taskRunGVR     = schema.GroupVersionResource{Group: "tekton.dev", Resource: "taskruns"}
	taskGVR        = schema.GroupVersionResource{Group: "tekton.dev", Resource: "tasks"}
)

// Details carries everything the describe renderer prints for one artifact.
type Details struct {
	Namespace string
	// PipelineRun is the parent PipelineRun; empty for a standalone
	// TaskRun that is not owned by one.
	PipelineRun string
	// TaskRun and Task identify the producer: TaskRun is the object name,
	// Task the pipeline task name (the pipeline task name of a standalone
	// TaskRun defaults to its object name).
	TaskRun string
	Task    string
	// Name is the selection name: the pipeline-level output name in
	// --pipelinerun mode, the task-level declaration name in --taskrun
	// mode. DeclaredName is the task-level declaration name in all modes.
	Name         string
	DeclaredName string
	// Type ("content"/"reference") and MediaType come from the producing
	// task's declaration, with the OCI storage ref's ContentType taking
	// precedence for MediaType.
	Type      string
	MediaType string
	Subject   bool
	// Backend is the storage backend: "inline", "oci" or "reference".
	Backend string
	Size    int64
	Values  []pipelinev1.ArtifactValue
	// Consumers lists the tasks that consumed this artifact, with the
	// input name each bound it as.
	Consumers []Consumer
	// Annotations are the OCI manifest annotations (dev.tekton.artifact/*),
	// fetched from the registry for OCI-backed artifacts. A fetch failure
	// degrades just this section, not the describe.
	Annotations map[string]string
	// AttachedTo names the subject this artifact is attached to as a
	// referrer, resolved from the manifest's subject digest against the
	// run's artifacts; URI is empty when only the digest is known.
	AttachedTo *AttachedRef
	// CreatedAt is the producing PipelineRun's creation time; the
	// namespace fan-out orders results by it, newest first.
	CreatedAt metav1.Time
}

// AttachedRef identifies the subject a referrer artifact is attached to.
type AttachedRef struct {
	Name string
	URI  string
}

// Consumer identifies one consuming task of an artifact.
type Consumer struct {
	Task    string
	TaskRun string
	Input   string
}

// DescribePipelineRun assembles the details of the artifact <name> exposed
// by the PipelineRun's outputs. The name matches the pipeline-level output
// name; task-level declaration names are reported as DeclaredName.
func DescribePipelineRun(clis *cli.Clients, ns, prName, name string) (*Details, error) {
	pr, err := getPipelineRun(clis, ns, prName)
	if err != nil {
		return nil, err
	}

	var output *pipelinev1.Artifact
	if pr.Status.Artifacts != nil {
		for i := range pr.Status.Artifacts.Outputs {
			if pr.Status.Artifacts.Outputs[i].Name == name {
				output = &pr.Status.Artifacts.Outputs[i]
				break
			}
		}
	}

	children, err := childTaskRuns(clis, ns, pr)
	if err != nil {
		return nil, err
	}

	if output == nil {
		// A failed or still-running PipelineRun never aggregates
		// pipeline-level status.artifacts.outputs — only the child
		// TaskRuns that finished recorded their own. When nothing was
		// aggregated, fall back to the children's outputs; their
		// task-level names are all that exists for such a run. A
		// completed run keeps the explicit pipeline-level contract.
		avail := availableOutputs(pr, nil)
		if pr.Status.Artifacts == nil || len(pr.Status.Artifacts.Outputs) == 0 {
			if d := describeFromChildren(clis, ns, pr, children, name); d != nil {
				return d, nil
			}
			// suggest only names this mode can actually resolve
			avail = availableOutputs(pr, children)
		}
		return nil, notFoundError(name, prName, avail)
	}

	producer := findProducer(children, output)
	d := &Details{
		Namespace:   ns,
		PipelineRun: pr.Name,
		Name:        name,
		Subject:     output.Subject,
		Values:      output.Values,
		CreatedAt:   pr.CreationTimestamp,
	}
	if producer != nil {
		d.TaskRun = producer.tr.Name
		d.Task = producer.pipelineTask
		d.DeclaredName = producer.declaredName(output)
	}
	d.resolveConsumers(children, output, pr)
	if err := d.fillDeclaration(clis, ns, pr, producer); err != nil {
		// A declaration that cannot be resolved (e.g. a deleted Task)
		// degrades the Type/MediaType fields, not the whole describe.
		_ = err
	}
	d.classify()
	d.fillManifestDetails(clis, ns, serviceAccountOf(children, d.TaskRun), artifactPool(pr, children))
	return d, nil
}

// DescribeTaskRun assembles the details of the artifact <name> produced by
// the TaskRun. Consumers are resolved through the parent PipelineRun when
// the TaskRun has one.
func DescribeTaskRun(clis *cli.Clients, ns, trName, name string) (*Details, error) {
	tr, err := getTaskRun(clis, ns, trName)
	if err != nil {
		return nil, err
	}

	var output *pipelinev1.Artifact
	if tr.Status.Artifacts != nil {
		for i := range tr.Status.Artifacts.Outputs {
			if tr.Status.Artifacts.Outputs[i].Name == name {
				output = &tr.Status.Artifacts.Outputs[i]
				break
			}
		}
	}
	if output == nil {
		return nil, fmt.Errorf("failed to find artifact %q in taskrun %q", name, trName)
	}

	task := tr.Name
	if tr.Labels["tekton.dev/pipelineTask"] != "" {
		task = tr.Labels["tekton.dev/pipelineTask"]
	}
	d := &Details{
		Namespace:    ns,
		TaskRun:      tr.Name,
		Task:         task,
		Name:         name,
		DeclaredName: name,
		Subject:      output.Subject,
		Values:       output.Values,
	}

	// Consumers and the parent name come from the owning PipelineRun, if any.
	var pool []*pipelinev1.Artifact
	if prName := tr.Labels["tekton.dev/pipelineRun"]; prName != "" {
		if pr, err := getPipelineRun(clis, ns, prName); err == nil {
			d.PipelineRun = pr.Name
			children, err := childTaskRuns(clis, ns, pr)
			if err == nil {
				d.resolveConsumers(children, output, pr)
				pool = artifactPool(pr, children)
			}
		}
	}
	d.fillTaskSpecDeclaration(tr.Spec.TaskSpec, tr.Spec.TaskRef, ns, clis)
	d.classify()
	d.fillManifestDetails(clis, ns, tr.Spec.ServiceAccountName, pool)
	return d, nil
}

// DescribeNamespace assembles the details of every artifact named <name>
// across the PipelineRuns of the namespace, newest PipelineRun first. The
// name matches both the pipeline-level output names and the task-level
// declaration names, deduplicated by producing TaskRun and digest — the
// conventional names ("source", "test-results") are usually unique per
// run, but the union keeps the lookup working when a pipeline renames its
// tasks' artifacts.
func DescribeNamespace(clis *cli.Clients, ns, name string) ([]*Details, error) {
	var prs pipelinev1.PipelineRunList
	if err := actions.ListV1(pipelineRunGVR, clis, metav1.ListOptions{}, ns, &prs); err != nil {
		return nil, fmt.Errorf("failed to list pipelineruns in namespace %q", ns)
	}

	var results []*Details
	for i := range prs.Items {
		pr := &prs.Items[i]

		children, err := childTaskRuns(clis, ns, pr)
		if err != nil {
			continue // unreadable children degrade one run, not the scan
		}

		seen := map[string]bool{}
		if pr.Status.Artifacts != nil {
			for j := range pr.Status.Artifacts.Outputs {
				output := &pr.Status.Artifacts.Outputs[j]
				if output.Name != name {
					continue
				}
				d := describeFromOutput(clis, ns, pr, children, output, output.Name)
				seen[d.TaskRun+"/"+d.digestKey()] = true
				results = append(results, d)
			}
		}
		for _, child := range children {
			if child.tr.Status.Artifacts == nil {
				continue
			}
			for j := range child.tr.Status.Artifacts.Outputs {
				output := &child.tr.Status.Artifacts.Outputs[j]
				if output.Name != name {
					continue
				}
				key := child.tr.Name + "/" + digestKey(output.Values)
				if seen[key] {
					continue
				}
				seen[key] = true
				d := describeFromOutput(clis, ns, pr, children, output, name)
				results = append(results, d)
			}
		}
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("failed to find artifact %q in namespace %q", name, ns)
	}
	// newest PipelineRun first
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.Time.After(results[j].CreatedAt.Time)
	})
	return results, nil
}

// describeFromOutput builds Details for one artifact occurrence. name is
// the selection name (pipeline- or task-level); the producer resolution
// handles the case where output is the pipeline-level aggregate.
func describeFromOutput(clis *cli.Clients, ns string, pr *pipelinev1.PipelineRun, children []*childTaskRun, output *pipelinev1.Artifact, name string) *Details {
	d := &Details{
		Namespace:   ns,
		PipelineRun: pr.Name,
		Name:        name,
		Subject:     output.Subject,
		Values:      output.Values,
		CreatedAt:   pr.CreationTimestamp,
	}
	producer := findProducer(children, output)
	if producer != nil {
		d.TaskRun = producer.tr.Name
		d.Task = producer.pipelineTask
		d.DeclaredName = producer.declaredName(output)
	}
	d.resolveConsumers(children, output, pr)
	_ = d.fillDeclaration(clis, ns, pr, producer)
	d.classify()
	d.fillManifestDetails(clis, ns, serviceAccountOf(children, d.TaskRun), artifactPool(pr, children))
	return d
}

// describeFromChildren serves the failed/incomplete-run fallback: the
// pipeline-level outputs were never aggregated, so match the name against
// the children's own recorded outputs.
func describeFromChildren(clis *cli.Clients, ns string, pr *pipelinev1.PipelineRun, children []*childTaskRun, name string) *Details {
	for _, c := range children {
		if c.tr.Status.Artifacts == nil {
			continue
		}
		for i := range c.tr.Status.Artifacts.Outputs {
			if c.tr.Status.Artifacts.Outputs[i].Name == name {
				return describeFromOutput(clis, ns, pr, children, &c.tr.Status.Artifacts.Outputs[i], name)
			}
		}
	}
	return nil
}

// childTaskRun pairs a child TaskRun with its pipeline task name.
type childTaskRun struct {
	tr           *pipelinev1.TaskRun
	pipelineTask string
}

// childTaskRuns fetches the TaskRun children of a PipelineRun, skipping
// non-TaskRun children and children that cannot be fetched.
func childTaskRuns(clis *cli.Clients, ns string, pr *pipelinev1.PipelineRun) ([]*childTaskRun, error) {
	var children []*childTaskRun
	for _, child := range pr.Status.ChildReferences {
		if child.Kind != "TaskRun" && child.Kind != "" {
			continue
		}
		tr, err := getTaskRun(clis, ns, child.Name)
		if err != nil {
			continue
		}
		children = append(children, &childTaskRun{tr: tr, pipelineTask: child.PipelineTaskName})
	}
	return children, nil
}

// findProducer locates the child TaskRun whose outputs carry the values of
// the pipeline-level artifact: values match on URI first, digest second.
func findProducer(children []*childTaskRun, output *pipelinev1.Artifact) *childTaskRun {
	for _, child := range children {
		if child.tr.Status.Artifacts == nil {
			continue
		}
		for i := range child.tr.Status.Artifacts.Outputs {
			if valuesOverlap(child.tr.Status.Artifacts.Outputs[i].Values, output.Values) {
				return child
			}
		}
	}
	return nil
}

// declaredName resolves which output of the producer's declaration backs
// the artifact; the names usually match, but a producer with several
// outputs needs the value match to disambiguate.
func (c *childTaskRun) declaredName(output *pipelinev1.Artifact) string {
	if c.tr.Status.Artifacts == nil {
		return output.Name
	}
	for i := range c.tr.Status.Artifacts.Outputs {
		if valuesOverlap(c.tr.Status.Artifacts.Outputs[i].Values, output.Values) {
			return c.tr.Status.Artifacts.Outputs[i].Name
		}
	}
	return output.Name
}

// findConsumers lists the child TaskRuns whose artifact inputs carry the
// described artifact's values.
func findConsumers(children []*childTaskRun, output *pipelinev1.Artifact, producer string) []Consumer {
	var consumers []Consumer
	for _, child := range children {
		if child.tr.Name == producer || child.tr.Status.Artifacts == nil {
			continue
		}
		for i := range child.tr.Status.Artifacts.Inputs {
			input := &child.tr.Status.Artifacts.Inputs[i]
			if valuesOverlap(input.Values, output.Values) {
				consumers = append(consumers, Consumer{
					Task:    child.pipelineTask,
					TaskRun: child.tr.Name,
					Input:   input.Name,
				})
			}
		}
	}
	return consumers
}

// resolveConsumers merges the two consumption sources: TaskRun status
// inputs (recorded when the platform does) and the pipeline spec's
// artifact bindings. The spec is the reliable source — inputs are only
// fetched at runtime and are not recorded in TaskRun status — while the
// status scan stays for forward compatibility.
func (d *Details) resolveConsumers(children []*childTaskRun, output *pipelinev1.Artifact, pr *pipelinev1.PipelineRun) {
	consumers := findConsumers(children, output, d.TaskRun)
	consumers = append(consumers, consumersFromSpec(pr, d.Task, d.DeclaredName, children)...)
	seen := map[Consumer]bool{}
	d.Consumers = nil
	for _, c := range consumers {
		if !seen[c] {
			seen[c] = true
			d.Consumers = append(d.Consumers, c)
		}
	}
}

// consumersFromSpec derives consumers from the pipeline spec's artifact
// bindings: a task whose input's `from` references the producing task's
// output consumes the artifact.
func consumersFromSpec(pr *pipelinev1.PipelineRun, producerPipelineTask, producerArtifact string, children []*childTaskRun) []Consumer {
	if pr == nil || pr.Status.PipelineSpec == nil || producerPipelineTask == "" || producerArtifact == "" {
		return nil
	}
	origin := "tasks." + producerPipelineTask + ".outputs." + producerArtifact
	taskRunOf := func(pipelineTask string) string {
		for _, c := range children {
			if c.pipelineTask == pipelineTask {
				return c.tr.Name
			}
		}
		return ""
	}
	var consumers []Consumer
	for _, task := range pr.Status.PipelineSpec.Tasks {
		if task.Artifacts == nil || task.Name == producerPipelineTask {
			continue
		}
		for _, input := range task.Artifacts.Inputs {
			if input.From == origin {
				consumers = append(consumers, Consumer{
					Task:    task.Name,
					TaskRun: taskRunOf(task.Name),
					Input:   input.Name,
				})
			}
		}
	}
	return consumers
}

// fillDeclaration resolves the producing task's artifact declaration for
// Type and MediaType. Embedded taskSpecs are read from the PipelineRun's
// resolved spec; taskRef tasks fetch the Task object. A task-level match
// (fan-out mode) resolves the declaration from the TaskRun itself.
func (d *Details) fillDeclaration(clis *cli.Clients, ns string, pr *pipelinev1.PipelineRun, producer *childTaskRun) error {
	if producer != nil && pr != nil && pr.Status.PipelineSpec != nil {
		for i := range pr.Status.PipelineSpec.Tasks {
			pt := &pr.Status.PipelineSpec.Tasks[i]
			if pt.Name != producer.pipelineTask {
				continue
			}
			if pt.TaskSpec != nil {
				d.fromTaskSpec(&pt.TaskSpec.TaskSpec)
				return nil
			}
			if pt.TaskRef != nil {
				return d.fromTaskRef(clis, ns, pt.TaskRef)
			}
		}
	}
	if producer != nil {
		d.fillTaskSpecDeclaration(producer.tr.Spec.TaskSpec, producer.tr.Spec.TaskRef, ns, clis)
	}
	return nil
}

// fillTaskSpecDeclaration resolves the declaration from a TaskRun's own
// spec: embedded taskSpec first, taskRef second.
func (d *Details) fillTaskSpecDeclaration(taskSpec *pipelinev1.TaskSpec, taskRef *pipelinev1.TaskRef, ns string, clis *cli.Clients) {
	if taskSpec != nil {
		d.fromTaskSpec(taskSpec)
		return
	}
	_ = d.fromTaskRef(clis, ns, taskRef)
}

// fromTaskSpec reads Type, MediaType and Subject from the declaration
// matching DeclaredName.
func (d *Details) fromTaskSpec(spec *pipelinev1.TaskSpec) {
	if spec == nil || spec.Artifacts == nil || d.DeclaredName == "" {
		return
	}
	for _, decl := range spec.Artifacts.Outputs {
		if decl.Name == d.DeclaredName {
			d.Type = string(decl.Type)
			if d.MediaType == "" {
				d.MediaType = decl.MediaType
			}
			if decl.Subject {
				d.Subject = true
			}
			return
		}
	}
}

// fromTaskRef fetches the Task behind a taskRef and reads the declaration.
// Custom-task refs (Kind + APIVersion) and cluster-scoped kinds are out of
// scope: they carry no tekton.dev/v1 Task declarations.
func (d *Details) fromTaskRef(clis *cli.Clients, ns string, ref *pipelinev1.TaskRef) error {
	if ref == nil || ref.IsCustomTask() || (ref.Kind != "" && ref.Kind != pipelinev1.NamespacedTaskKind) {
		return nil
	}
	var task pipelinev1.Task
	if err := actions.GetV1(taskGVR, clis, ref.Name, ns, metav1.GetOptions{}, &task); err != nil {
		return fmt.Errorf("failed to find task %q", ref.Name)
	}
	d.fromTaskSpec(&task.Spec)
	return nil
}

// classify derives Backend and Size from the values, and takes MediaType
// from the OCI storage ref when present. The defaults keep the output
// meaningful when the declaration is unresolvable.
func (d *Details) classify() {
	if len(d.Values) == 0 {
		return
	}
	v := d.Values[0]
	d.Size = v.Size
	switch {
	case v.Inline != "":
		d.Backend = "inline"
	case v.Ref != nil:
		d.Backend = v.Ref.Backend
		if d.Backend == "" {
			d.Backend = "oci"
		}
		if v.Ref.ContentType != "" {
			d.MediaType = v.Ref.ContentType
		}
	default:
		d.Backend = "reference"
	}
	if d.Type == "" {
		if d.Backend == "reference" {
			d.Type = "reference"
		} else {
			d.Type = "content"
		}
	}
}

// fillManifestDetails fetches the OCI manifest metadata (annotations and
// the referrer subject) for OCI-backed artifacts, using the local docker
// credentials and the namespace's pull secrets. A fetch failure degrades
// the annotations and the Attached to line, not the whole describe.
// pool holds the run's other artifacts for resolving the subject digest
// to a name and URI; it may be nil.
func (d *Details) fillManifestDetails(clis *cli.Clients, ns, saName string, pool []*pipelinev1.Artifact) {
	var val *pipelinev1.ArtifactValue
	for i := range d.Values {
		if d.Values[i].Ref != nil {
			val = &d.Values[i]
			break
		}
	}
	if val == nil {
		return // inline or reference: no manifest to describe
	}

	details, err := fetchManifestDetails(*val, artifactKeychain(clis.Kube, ns, saName))
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to fetch manifest details for artifact %q: %v\n", d.Name, err)
		return
	}
	if details == nil {
		return
	}
	if len(details.Annotations) > 0 {
		d.Annotations = details.Annotations
	}
	if details.Subject != nil {
		d.AttachedTo = resolveSubject(details.Subject.Digest, pool)
	}
}

// resolveSubject maps the manifest's subject digest onto a sibling
// artifact from the same run — "Attached to: built-image (uri)" — or
// falls back to the bare digest when no sibling matches.
func resolveSubject(subjectDigest string, pool []*pipelinev1.Artifact) *AttachedRef {
	for _, art := range pool {
		if art == nil {
			continue
		}
		for _, v := range art.Values {
			if digestMapHas(v.Digest, subjectDigest) ||
				(v.Uri != "" && strings.HasSuffix(v.Uri, "@"+subjectDigest)) {
				return &AttachedRef{Name: art.Name, URI: v.Uri}
			}
		}
	}
	return &AttachedRef{Name: subjectDigest}
}

// digestMapHas reports whether a digest map contains the wanted digest.
func digestMapHas(digests map[pipelinev1.Algorithm]string, want string) bool {
	for _, hex := range digests {
		if hex == want || "sha256:"+hex == want {
			return true
		}
	}
	return false
}

// artifactPool collects the artifacts of a run — pipeline-level outputs
// plus every child TaskRun's outputs — for subject resolution.
func artifactPool(pr *pipelinev1.PipelineRun, children []*childTaskRun) []*pipelinev1.Artifact {
	var pool []*pipelinev1.Artifact
	if pr != nil && pr.Status.Artifacts != nil {
		for i := range pr.Status.Artifacts.Outputs {
			pool = append(pool, &pr.Status.Artifacts.Outputs[i])
		}
	}
	for _, c := range children {
		if c.tr.Status.Artifacts == nil {
			continue
		}
		for i := range c.tr.Status.Artifacts.Outputs {
			pool = append(pool, &c.tr.Status.Artifacts.Outputs[i])
		}
	}
	return pool
}

// serviceAccountOf returns the service account of the producing TaskRun
// among the children, falling back to the default account name.
func serviceAccountOf(children []*childTaskRun, taskRun string) string {
	for _, c := range children {
		if c.tr.Name == taskRun && c.tr.Spec.ServiceAccountName != "" {
			return c.tr.Spec.ServiceAccountName
		}
	}
	return "default"
}

// valuesOverlap reports whether any value of as matches any of bs on URI
// or sha256 digest.
func valuesOverlap(as, bs []pipelinev1.ArtifactValue) bool {
	for _, a := range as {
		for _, b := range bs {
			if valueMatch(a, b) {
				return true
			}
		}
	}
	return false
}

func valueMatch(a, b pipelinev1.ArtifactValue) bool {
	if a.Uri != "" && a.Uri == b.Uri {
		return true
	}
	return digestKey([]pipelinev1.ArtifactValue{a}) == digestKey([]pipelinev1.ArtifactValue{b}) &&
		digestKey([]pipelinev1.ArtifactValue{a}) != ""
}

// digestKey renders the sha256 digest of a value set for identity
// comparisons; empty when no digest is recorded.
func digestKey(values []pipelinev1.ArtifactValue) string {
	for _, v := range values {
		for algo, digest := range v.Digest {
			if string(algo) == "sha256" {
				return digest
			}
		}
	}
	return ""
}

func (d *Details) digestKey() string {
	return digestKey(d.Values)
}

func getPipelineRun(clis *cli.Clients, ns, name string) (*pipelinev1.PipelineRun, error) {
	var pr pipelinev1.PipelineRun
	if err := actions.GetV1(pipelineRunGVR, clis, name, ns, metav1.GetOptions{}, &pr); err != nil {
		return nil, fmt.Errorf("failed to find pipelinerun %q", name)
	}
	return &pr, nil
}

func getTaskRun(clis *cli.Clients, ns, name string) (*pipelinev1.TaskRun, error) {
	var tr pipelinev1.TaskRun
	if err := actions.GetV1(taskRunGVR, clis, name, ns, metav1.GetOptions{}, &tr); err != nil {
		return nil, fmt.Errorf("failed to find taskrun %q", name)
	}
	return &tr, nil
}

// notFoundError names the available artifacts so the user self-corrects in
// one step.
func notFoundError(name, prName string, available []string) error {
	if len(available) == 0 {
		return fmt.Errorf("failed to find artifact %q in pipelinerun %q: the run recorded no artifacts", name, prName)
	}
	return fmt.Errorf("failed to find artifact %q in pipelinerun %q: available artifacts: %s",
		name, prName, strings.Join(available, ", "))
}

// availableOutputs lists the names a describe could have matched: the
// pipeline-level outputs first, then any child TaskRun outputs not
// already listed — a failed run has only the latter.
func availableOutputs(pr *pipelinev1.PipelineRun, children []*childTaskRun) []string {
	var names []string
	seen := map[string]bool{}
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	if pr.Status.Artifacts != nil {
		for _, output := range pr.Status.Artifacts.Outputs {
			add(output.Name)
		}
	}
	for _, c := range children {
		if c.tr.Status.Artifacts == nil {
			continue
		}
		for _, output := range c.tr.Status.Artifacts.Outputs {
			add(output.Name)
		}
	}
	return names
}
