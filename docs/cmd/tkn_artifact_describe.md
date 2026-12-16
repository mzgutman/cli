## tkn artifact describe

Get the details of one artifact

***Aliases**: desc*

### Usage

```
tkn artifact describe
```

### Synopsis

Get the details of one artifact: name, type, producer, backend, values, consumers and referrers, for both the OCI and the inline storage backend.

The artifact is selected by name. The scope is optional: --pipelinerun or --taskrun narrow the lookup to one run; without a scope every PipelineRun of the namespace that produced an artifact with that name is described.

### Examples

Describe the source artifact of a PipelineRun:

    tkn artifact describe source --pipelinerun build-and-test-pb4n4

Describe an inline artifact:

    tkn artifact describe test-results --pipelinerun build-and-test-pb4n4

Describe every artifact named source in a namespace:

    tkn artifact describe source -n my-namespace


### Options

```
  -h, --help                 help for describe
      --pipelinerun string   describe the artifact of this PipelineRun
      --taskrun string       describe the artifact of this TaskRun
```

### Options inherited from parent commands

```
  -C, --no-color   disable coloring (default: false)
```

### SEE ALSO

* [tkn artifact](tkn_artifact.md)	 - Manage Tekton Artifacts

