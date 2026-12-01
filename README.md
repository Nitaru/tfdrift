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
   ends in `natgateway/nat-...`). A few types need extra IDs from the state, found on the live run below: `aws_key_pair`
   (its state `arn` uses the key name, AWS uses `key-pair/key-...`, so `key_pair_id` is used) and `aws_instance` (the volumes it
   creates carry its tags but have no resource of their own, so `root_block_device`/`ebs_block_device` volume IDs are used).
   Names after a `:` are deliberately not matched: an SNS topic called `cpu-high` must not be hidden by an alarm called `cpu-high`.

**Why only orphans, not the opposite** (in the state, gone from AWS): `terraform plan -refresh-only` already reports that, and the
Tagging API cannot see untaggable types such as `aws_route_table_association`, so checking that direction here would be mostly
false alarms.

## Results (measured 2026-12-01, against my AWS account)

**Full stack up** ([aws-terraform-hands-on](https://github.com/Nitaru/AWS-Terraform-Hands-On), 46 resources, plus the bootstrap
stack). AWS returned 40 tagged ARNs; the state files hold 52 managed resources (the rest are untaggable: route table
associations, policy attachments, IAM).

| Run | Result |
|---|---|
| First version | 36 matched, **4 orphans**, exit 1. Two were false positives: the bastion's key pair and its root EBS volume (see "Compare" above). |
| After fixing the matching (with tests) | 38 matched, 2 orphans: the KMS keys explained below |
| Same, `-ignore` for those two keys | 38 matched, 2 ignored, **exit 0** |
| **The original bug, replayed:** NAT gateway removed from a copy of the state, AWS unchanged | **1 orphan: exactly that NAT gateway**, exit 1 |

The live NAT gateway (which has no `arn` in state) matched through the "after the last `/`" rule.

**Right after `terraform destroy`** (46 destroyed; the EC2 API showed 0 instances, NAT gateways, Elastic IPs and load
balancers), tfdrift reported 12 EC2 orphans besides the KMS keys. Every one of them was already gone: the instance
terminated, the NAT gateway deleted, the rest NotFound. The Tagging API keeps listing deleted EC2 resources. I ran tfdrift
every 2 minutes to measure for how long:

| Minutes after destroy | Deleted resources still listed |
|---|---|
| 0 to 70 | 12 of 12 |
| 72 | 11 |
| 90 (end of the measurement) | 8, including the NAT gateway and the instance |

So do not run tfdrift within about 1.5 hours of a destroy in the same account, or it will report resources that no longer
exist. An SNS topic, by contrast, left the listing immediately.

**Stack destroyed** (only the bootstrap stack live):

| Run | Result |
|---|---|
| dev + bootstrap state | state bucket matched, 2 orphans (KMS keys), exit 1 |
| plus an SNS topic I created by hand with the tag | the topic reported as an orphan on the **first** run |
| right after deleting the topic | gone from the report immediately |
| `-region us-east-1` | the API returned 403 for my IAM user; tfdrift printed it and exited 2 |

The two KMS keys are a real finding, and a lesson. `terraform destroy` removed them from the state, but AWS keeps a deleted
KMS key for a 7 to 30 day waiting period (`PendingDeletion`), tags included. tfdrift is right that they exist outside
Terraform; its "import or delete them" hint is wrong for them, since they are already being deleted. `-ignore` handles them.

## What is tested

`go test ./...`, run by CI on every push (with the race detector):

- **State parsing:** a realistic fixture with a data source, a module, `count` indexes, a `for_each` string key, a NAT gateway
  without `arn`, a root resource, a key pair and an instance with root and extra EBS volumes. Bad input (not JSON, format v3, no version) must return an error.
- **Matching:** a table test with each rule, including the orphaned-NAT scenario from the story above. To check that these
  tests can fail, I disabled the "after the last `/`" rule, then the extra-ID rule: two cases failed each time, as they should.
- **AWS adapter:** a fake API serving two pages. The test checks that resources from both pages are returned, that the second
  call sends the token from the first, that the tag filter is right, and that API errors are wrapped rather than swallowed.
- **CLI:** exit codes and output for clean, orphan found, orphan ignored, missing flags, missing file, an AWS error, and
  reading the state from stdin. These run against a fake AWS.

## What is not tested, and known blind spots

- **Resource types my stack does not use.** Other types may have the same ARN quirks as key pairs; each one found needs a rule
  and a test. Volumes attached to ASG instances were not checked (those instances are not tagged in my stack).
- **IAM is invisible.** My OIDC role and provider carry the tag, but the Tagging API in eu-north-1 does not return them, and
  us-east-1 refused my user (403). IAM orphans would be missed.
- **Untagged resources are invisible.** That includes anything created outside the provider's `default_tags`, and things AWS
  creates on your behalf (the network interface behind a NAT gateway).
- **Recently deleted EC2 resources** stay in the Tagging API for over 90 minutes (measured above) and show up as orphans.
  A fix would be to confirm each EC2 orphan with a `Describe*` call before reporting it; not built.
- **One region per run.** Run it once per region you use.
- **Remote state is read through `terraform state pull`**, not directly from S3.
- **Large accounts.** Pagination is tested with a fake API, but never against more than 100 real resources.
