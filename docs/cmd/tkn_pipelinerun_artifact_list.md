## tkn pipelinerun artifact list

List artifacts from a PipelineRun

***Aliases**: ls*

### Usage

```
tkn pipelinerun artifact list
```

### Synopsis

List the artifacts recorded on a PipelineRun, or on every PipelineRun in a namespace.

### Examples

List all artifacts from a PipelineRun:

    tkn pipelinerun artifact list --pipelinerun build-and-test-pb4n4

Filter by type ('content' or 'reference'):

    tkn pipelinerun artifact list --pipelinerun build-and-test-pb4n4 --type content

List all artifacts for all PipelineRuns in the current namespace:

    tkn pipelinerun artifact list

List all artifacts for all PipelineRuns in the given namespace:

    tkn pipelinerun artifact list --namespace my-namespace

List all artifacts for all PipelineRuns across every namespace:

    tkn pipelinerun artifact list --all-namespaces


### Options

```
  -A, --all-namespaces       search the PipelineRun across all namespaces
  -h, --help                 help for list
      --no-headers           do not print column headers with output (default print column headers with output)
  -o, --output string        Output format. One of: json|ndjson|wide
      --pipelinerun string   List artifacts produced by this PipelineRun
      --type string          Filter by artifact type. One of: content|reference
```

### Options inherited from parent commands

```
  -C, --no-color   disable coloring (default: false)
```

### SEE ALSO

* [tkn pipelinerun artifact](tkn_pipelinerun_artifact.md)	 - Manage Tekton Artifacts for a PipelineRun

