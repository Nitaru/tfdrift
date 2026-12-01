# Learning Go with tfdrift

You write the core of this tool; each step has tests that define "done". Run them, read the failure, change code, repeat.

```sh
cd ~/Devops/tfdrift
go test ./internal/state/ -v      # run the tests for one package, with names
go vet ./...                      # catches common mistakes
gofmt -w .                        # formats your code the standard Go way (always run before committing)
```

Editor: VS Code with the official "Go" extension (it installs gopls, which shows errors as you type and completes code).

---

## Step 1: read a Terraform state file (`internal/state/state.go`)

**Goal:** turn the JSON in `internal/state/testdata/terraform.tfstate` into a `[]Resource`. Open that file first and look at its shape:
a top-level object with `version` and a `resources` array; each resource has `mode`, `type`, `name`, sometimes `module`, and an
`instances` array; each instance has `attributes` (with `id`, sometimes `arn`) and sometimes `index_key`.

### The Go you need

**1. Structs that mirror JSON.** Describe the parts of the JSON you care about; the decoder fills them in and ignores the rest.
The text in backquotes is a *struct tag*: it tells the decoder which JSON key goes into which field.

```go
type person struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
	Pets []pet  `json:"pets"`   // a JSON array of objects becomes a slice of structs
}
type pet struct {
	Kind string `json:"kind"`
}
```

A struct can contain another struct, so you can mirror nested JSON (`resources` → `instances` → `attributes`) with several small
types. They can stay lowercase (unexported): only this package uses them.

**2. Decoding.** `r` is an `io.Reader` (a file, a string, a network response: anything you can read bytes from).

```go
var p person
if err := json.NewDecoder(r).Decode(&p); err != nil {   // &p: "here is where to write"; Decode fills p in place
	return nil, fmt.Errorf("reading state: %w", err)     // %w wraps the original error so callers can still inspect it
}
```

**3. Errors are values, not exceptions.** A Go function that can fail returns `(result, error)`. The caller checks `if err != nil`
right away. To create a new error: `fmt.Errorf("state version %d is not supported", v)`.

**4. "Missing" versus "zero".** If `version` is absent from the JSON, an `int` field stays `0`, so you cannot tell "missing" from
"0". One test sends no version at all. A *pointer* (`*int`) stays `nil` when the key is missing:

```go
Version *int `json:"version"`
...
if f.Version == nil || *f.Version != 4 { ... }   // *f.Version reads the number the pointer points to
```

**5. Loops and slices.**

```go
var out []Resource                 // an empty slice (nil is fine to append to)
for _, res := range f.Resources {  // range gives (index, value); _ ignores the index
	if res.Mode != "managed" {
		continue                     // skip to the next item
	}
	out = append(out, Resource{Type: res.Type})   // append returns the grown slice: always reassign
}
```

**6. The tricky one: `index_key` can be a number or a string.** Use the type `any` (any value at all), then a *type switch* to
see what the decoder put there. Careful: **JSON numbers decode as `float64`** when the target is `any`, not `int`.

```go
IndexKey any `json:"index_key"`
...
switch k := in.IndexKey.(type) {
case float64:
	addr += fmt.Sprintf("[%d]", int(k))   // 0.0 -> "[0]"
case string:
	addr += fmt.Sprintf("[%q]", k)        // %q adds the double quotes: cpu-high -> ["cpu-high"]
}                                         // no case matches when index_key is absent (nil): add nothing
```

**7. Building strings.** `+` joins strings: `res.Type + "." + res.Name`. Add the module prefix only when `res.Module != ""`.

### How to work through it
1. Write the structs that mirror the JSON. Run the tests: they still fail, but now with a different message.
2. Decode and check the version. `TestParseRejectsBadInput` should stay green, now for the right reason.
3. Loop, skip data sources, build each Resource. `TestParseSkipsDataSources`, then `TestParseFixture`, turn green.
4. When it fails, read the test output: `TestParseFixture` prints every resource you returned next to what it expected.

Stuck for more than 15 minutes on one thing? Ask. Getting unstuck quickly is part of learning, not cheating.

When all three tests pass, run `gofmt -w . && go vet ./...` and tell me "step 1 done": I review it like a pull request.

---

## Next steps (later)
2. **The comparison** (`internal/drift`): given what Terraform has and what AWS has, report orphans and ghosts. Maps and table tests.
3. **AWS** (I write it, you read it): the Resource Groups Tagging API behind an interface, so step 2 never needs AWS in tests.
4. **CLI, CI and a live run** against your real stack, then a README with measured results, and a LinkedIn post.
