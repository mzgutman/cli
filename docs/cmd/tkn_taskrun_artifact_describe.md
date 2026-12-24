## tkn taskrun artifact describe

Show details of a specific artifact

***Aliases**: desc*

### Usage

```
tkn taskrun artifact describe
```

### Synopsis

Get the details of one artifact: name, type, producer, backend, values,
consumers and referrers, for both the OCI and the inline storage backend.

The artifact is selected by name. The scope is optional: --taskrun narrows the
lookup to one TaskRun; without it every PipelineRun of the namespace that
produced an artifact with that name is described.

### Examples

Describe the source artifact of a TaskRun:

    tkn taskrun artifact describe source --taskrun build-and-test-pb4n4-git-clone

Describe an inline artifact:

    tkn taskrun artifact describe test-results --taskrun build-and-test-pb4n4-run-tests

Describe every artifact named source in a namespace:

    tkn taskrun artifact describe source -n my-namespace


### Options

```
  -h, --help             help for describe
      --taskrun string   describe the artifact of this TaskRun
```

### Options inherited from parent commands

```
  -C, --no-color   disable coloring (default: false)
```

### SEE ALSO

* [tkn taskrun artifact](tkn_taskrun_artifact.md)	 - Manage Tekton Artifacts for a TaskRun

