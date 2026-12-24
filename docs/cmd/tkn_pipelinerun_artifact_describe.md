## tkn pipelinerun artifact describe

Show details of a specific artifact

***Aliases**: desc*

### Usage

```
tkn pipelinerun artifact describe
```

### Synopsis

Get the details of one artifact: name, type, producer, backend, values,
consumers and referrers, for both the OCI and the inline storage backend.

The artifact is selected by name. The scope is optional: --pipelinerun narrows the
lookup to one PipelineRun; without it every PipelineRun of the namespace that
produced an artifact with that name is described.

### Examples

Describe the source artifact of a PipelineRun:

    tkn pipelinerun artifact describe source --pipelinerun build-and-test-pb4n4

Describe an inline artifact:

    tkn pipelinerun artifact describe test-results --pipelinerun build-and-test-pb4n4

Describe every artifact named source in a namespace:

    tkn pipelinerun artifact describe source -n my-namespace


### Options

```
  -h, --help                 help for describe
      --pipelinerun string   describe the artifact of this PipelineRun
```

### Options inherited from parent commands

```
  -C, --no-color   disable coloring (default: false)
```

### SEE ALSO

* [tkn pipelinerun artifact](tkn_pipelinerun_artifact.md)	 - Manage Tekton Artifacts for a PipelineRun

