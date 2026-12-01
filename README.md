# tfdrift

Lists AWS resources that carry your project's tag but appear in no Terraform state file: **orphans**. They keep billing,
and `terraform destroy` will never remove them, because Terraform does not know they exist.

```sh
go install github.com/Nitaru/tfdrift/cmd/tfdrift@latest

terraform state pull | tfdrift -tag Project=my-project -region eu-north-1 -
tfdrift -tag Project=my-project main.tfstate bootstrap.tfstate      # several stacks share one tag
```

Exit status: `0` no orphans, `1` orphans found, `2` error. A scheduled CI job can fail on `1`.
`-ignore ARN-prefix` (repeatable) reports matching orphans as ignored instead. AWS credentials come from the default chain;
the only permission needed is `tag:GetResources`.

## Why it exists

An interrupted `terraform apply` in my [AWS project](https://github.com/Nitaru/AWS-Terraform-Hands-On#things-that-went-wrong-and-what-they-taught-me)
created a NAT gateway that never reached the state file. It billed by the hour, and destroy would have left it behind. The
only clue was a plan that said 30 to add instead of 45. tfdrift makes that check explicit instead of relying on someone
noticing a number.

## How it works

1. **Read the state** (`internal/state`): every managed instance in a v4 state file, with its address, `id` and `arn`.
   Data sources are skipped; `count` and `for_each` instances are listed one by one.
2. **Ask AWS** (`internal/awslive`): one Resource Groups Tagging API query, `GetResources` filtered on the tag, following
   pagination. One call covers every taggable service in the region, so the tool needs a single read-only permission
   (`tag:GetResources`) instead of one `List*` permission per resource type.
3. **Compare** (`internal/drift`): a tagged ARN is accounted for when a state resource has the same ARN, an ID equal to the
   whole ARN (SNS topics), or an ID equal to the part after the last `/` (NAT gateways have no `arn` in state, but their ARN
   ends in `natgateway/nat-...`). Names after a `:` are deliberately not matched: an SNS topic called `cpu-high` must not be
   hidden by an alarm called `cpu-high`.

**Why only orphans, not the opposite** (in the state, gone from AWS): `terraform plan -refresh-only` already reports that, and the
Tagging API cannot see untaggable types such as `aws_route_table_association`, so checking that direction here would be mostly
false alarms.

## Results (measured 2026-12-01, against my AWS account)

The main stack was destroyed at the time, so its state was empty; the bootstrap stack (the state bucket) was live.

| Run | What AWS had with the tag | Result |
|---|---|---|
| dev state only | state bucket, 2 KMS keys | 3 orphans, exit 1. Correct: the bucket belongs to another state. |
| dev + bootstrap state | same | bucket matched, 2 orphans (the KMS keys), exit 1 |
| same, plus an SNS topic I created by hand with the tag | + the topic | the topic reported as an orphan on the **first** run, exit 1 |
| same, right after deleting the topic | | topic gone from the report immediately |
| `-region us-east-1` | | the API returned 403 for my IAM user; tfdrift printed it and exited 2 |

The two KMS keys are a real finding, and a lesson. `terraform destroy` removed them from the state, but AWS keeps a deleted
KMS key for a 7 to 30 day waiting period (`PendingDeletion`) and it keeps its tags. tfdrift is right that they exist outside
Terraform; its "import or delete them" hint is wrong for them, since they are already being deleted. `-ignore
arn:aws:kms:` silences them until then.

## What is tested

`go test ./...`, run by CI on every push (with the race detector):

- **State parsing:** a realistic fixture with a data source, a module, `count` indexes, a `for_each` string key, a NAT gateway
  without `arn` and a root resource. Bad input (not JSON, format v3, no version) must return an error.
- **Matching:** a table test with each rule, including the orphaned-NAT scenario from the story above. To check that these
  tests can fail, I disabled the "after the last `/`" rule: two cases failed, as they should.
- **AWS adapter:** a fake API serving two pages. The test checks that resources from both pages are returned, that the second
  call sends the token from the first, that the tag filter is right, and that API errors are wrapped rather than swallowed.
- **CLI:** exit codes and output for clean, orphan found, orphan ignored, missing flags, missing file, an AWS error, and
  reading the state from stdin. These run against a fake AWS.

## What is not tested, and known blind spots

- **The NAT gateway ID rule against a live NAT gateway.** It is covered by unit tests only. A live check needs the full stack
  up, which costs money; not done yet.
- **IAM is invisible.** My OIDC role and provider carry the tag, but the Tagging API in eu-north-1 does not return them, and
  us-east-1 refused my user (403). IAM orphans would be missed.
- **Untagged resources are invisible.** That includes anything created outside the provider's `default_tags`, and things AWS
  creates on your behalf (the network interface behind a NAT gateway).
- **One region per run.** Run it once per region you use.
- **Remote state is read through `terraform state pull`**, not directly from S3.
- **Large accounts.** Pagination is tested with a fake API, but never against more than 100 real resources.
