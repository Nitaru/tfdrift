// Package state reads a Terraform state file and lists the resources Terraform believes it manages.
package state

import (
	"errors"
	"io"
)

// Resource is one real object that Terraform manages: one instance of a resource block.
// A block with count = 2 gives two Resources.
type Resource struct {
	Address string // as Terraform prints it: module.network.aws_subnet.public[0]
	Type    string // aws_subnet
	ID      string // the "id" attribute: subnet-0aaa1111bbbb22223
	ARN     string // the "arn" attribute, or "" when the resource has none (aws_nat_gateway has none)
}

// Parse reads a Terraform state file (format version 4) and returns one Resource per managed instance,
// in the order they appear in the file.
//
// Rules (internal/state/state_test.go checks each one):
//   - Only "mode": "managed" counts. Data sources ("mode": "data") are lookups, not things Terraform created: skip them.
//   - Each entry in "instances" is one Resource.
//   - Address is: the "module" value and a dot when there is one, then type.name, then the index:
//     [0] when "index_key" is a number, ["cpu-high"] when it is a string, nothing when it is absent.
//   - ID and ARN come from the instance's "attributes"; a missing "arn" gives "".
//   - Return an error if the input is not valid JSON, or if "version" is not 4.
//
// YOUR TURN: replace the body. LEARNING.md, step 1, has the Go you need.
func Parse(r io.Reader) ([]Resource, error) {
	return nil, errors.New("not implemented yet")
}
