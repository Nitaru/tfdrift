# tfdrift

Finds AWS resources that Terraform does not know about, and resources Terraform thinks exist but AWS no longer has.

**Why it exists.** An interrupted `terraform apply` in my
[AWS project](https://github.com/Nitaru/AWS-Terraform-Hands-On#things-that-went-wrong-and-what-they-taught-me) created a NAT gateway that
never reached the state file. `terraform destroy` would never have removed it, and it billed by the hour. The only clue was a plan
that said 30 to add instead of 45. tfdrift makes that check explicit: it reads the state, asks AWS which resources carry the
project's tag, and reports:

- **orphans:** tagged resources in AWS that are not in the state (they keep billing, and destroy will not remove them)
- **ghosts:** resources in the state that AWS no longer has (someone deleted them by hand; the next plan will recreate them)

**Status:** being built step by step (see LEARNING.md). Not usable yet.
