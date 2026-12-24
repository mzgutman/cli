## tkn taskrun artifact list

List artifacts from a TaskRun

***Aliases**: ls*

### Usage

```
tkn taskrun artifact list
```

### Synopsis

List the artifacts recorded on a TaskRun, or on every TaskRun in a namespace.

### Examples

List all artifacts from a TaskRun:

    tkn taskrun artifact list --taskrun build-and-test-pb4n4-build-image

Filter by type ('content' or 'reference'):

    tkn taskrun artifact list --taskrun build-and-test-pb4n4-build-image --type content

List all artifacts for all TaskRuns in the current namespace:

    tkn taskrun artifact list

List all artifacts for all TaskRuns in the given namespace:

    tkn taskrun artifact list --namespace my-namespace

List all artifacts for all TaskRuns across every namespace:

    tkn taskrun artifact list --all-namespaces


### Options

```
  -A, --all-namespaces   search the TaskRun across all namespaces
  -h, --help             help for list
      --no-headers       do not print column headers with output (default print column headers with output)
  -o, --output string    Output format. One of: json|ndjson|wide
      --taskrun string   List artifacts produced by this TaskRun
      --type string      Filter by artifact type. One of: content|reference
```

### Options inherited from parent commands

```
  -C, --no-color   disable coloring (default: false)
```

### SEE ALSO

* [tkn taskrun artifact](tkn_taskrun_artifact.md)	 - Manage Tekton Artifacts for a TaskRun

