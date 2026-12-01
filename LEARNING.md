# Learning Go with tfdrift

The code is commented for reading. Go through it in this order, run the tests after each file, then rebuild it yourself
(see "Rebuild it" at the end).

```sh
cd ~/Devops/tfdrift
go test ./... -v                  # every test, with names
go test ./internal/drift/ -run 'TestFind/nat' -v   # one subtest
go vet ./...                      # catches common mistakes
gofmt -w .                        # standard formatting (CI fails without it)
go build -o tfdrift ./cmd/tfdrift && ./tfdrift     # build and see the usage
```

## Reading order

| # | File | What to look for |
|---|---|---|
| 1 | `internal/state/state.go` | Structs with JSON tags that mirror the file, `*int` to tell "missing" from 0, `any` plus a type switch for `index_key` (JSON numbers become `float64`!), errors wrapped with `%w`. |
| 2 | `internal/state/state_test.go` | `reflect.DeepEqual` to compare slices of structs; `t.Run` subtests for each bad input. |
| 3 | `internal/drift/drift.go` | A `map[string]struct{}` used as a set, the "comma ok" lookup `_, ok := m[k]`, slicing a string `arn[i+1:]`, sorting for stable output. |
| 4 | `internal/drift/drift_test.go` | The **table test**, the most common Go test pattern: one row per scenario, one loop. |
| 5 | `internal/awslive/awslive.go` | Depending on an **interface** (anything with a `GetResources` method) instead of the concrete AWS client, and the SDK paginator. |
| 6 | `internal/awslive/awslive_test.go` | A hand-written fake that records its calls. No mock framework is needed: the fake only has to satisfy the interface. |
| 7 | `cmd/tfdrift/main.go` | `main` stays tiny and `run` takes its inputs as parameters (args, stdin, stdout, a lister func), so it can be tested. A custom `flag.Value` for a repeatable flag, `context.WithTimeout`, `defer`, exit codes. |
| 8 | `cmd/tfdrift/main_test.go` | `bytes.Buffer` as a fake stdout; testing the whole CLI against a fake AWS. |

## Ideas worth being able to explain in an interview

- **Why an interface at the AWS boundary?** The comparison logic is tested in milliseconds without credentials or a network;
  only the thin adapter touches AWS.
- **Why the Tagging API?** One read-only permission covers every service. The price is its blind spots (untagged resources,
  IAM), and the README lists them.
- **Why exit codes 0, 1 and 2?** So CI can tell "drift found" apart from "the tool broke".
- **Why does the KMS result matter?** Destroy does not mean gone: KMS keys wait 7 to 30 days in `PendingDeletion`.

## Rebuild it

1. `git checkout -b rebuild`, then empty the body of `state.Parse` (leave the tests) and write it again until
   `go test ./internal/state/` passes.
2. Do the same for `drift.Find`.
3. Add a feature with its test first. Two good ones:
   - a `-json` flag that prints the report as JSON (`encoding/json`, `json.MarshalIndent`);
   - looking up each orphaned KMS key's state and printing "pending deletion" next to it. This needs a second small
     interface for the KMS `DescribeKey` call, and a fake in the test.
