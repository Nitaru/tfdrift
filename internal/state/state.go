// Package state reads a Terraform state file and lists the resources Terraform believes it manages.
package state

import (
	"encoding/json"
	"fmt"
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

// The types below mirror only the parts of the state JSON we need; the decoder ignores every other key.
// They are lowercase (unexported) because nothing outside this package should depend on the file layout.

// stateFile is the whole file: {"version": 4, "resources": [...]}.
type stateFile struct {
	// *int, not int: a missing "version" leaves the pointer nil, so "missing" and "0" stay distinguishable.
	Version   *int       `json:"version"`
	Resources []resource `json:"resources"`
}

// resource is one resource block: {"module": "...", "mode": "managed", "type": "aws_subnet", "name": "public", "instances": [...]}.
type resource struct {
	Module    string     `json:"module"` // "" at the root, "module.network" inside a module
	Mode      string     `json:"mode"`   // "managed" or "data"
	Type      string     `json:"type"`
	Name      string     `json:"name"`
	Instances []instance `json:"instances"`
}

// instance is one object created by that block (count/for_each create several).
type instance struct {
	// index_key is a number (count), a string (for_each) or absent, so the field must accept any JSON value.
	IndexKey   any        `json:"index_key"`
	Attributes attributes `json:"attributes"`
}

type attributes struct {
	ID  string `json:"id"`
	ARN string `json:"arn"` // stays "" when the key is absent, which is exactly what Resource.ARN wants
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
func Parse(r io.Reader) ([]Resource, error) {
	var f stateFile
	// Decode fills f in place, which is why it gets &f (the address of f), not f.
	if err := json.NewDecoder(r).Decode(&f); err != nil {
		// %w wraps err: the caller sees our context and can still inspect the original error with errors.Is/As.
		return nil, fmt.Errorf("reading state: %w", err)
	}
	if f.Version == nil {
		return nil, fmt.Errorf("reading state: no \"version\" key, this is not a Terraform state file")
	}
	if *f.Version != 4 { // *f.Version reads the int the pointer points to
		return nil, fmt.Errorf("reading state: format version %d is not supported (want 4, Terraform 0.12 and later)", *f.Version)
	}

	var out []Resource // nil slice: append works on it, and it means "none" if nothing is found
	for _, res := range f.Resources {
		if res.Mode != "managed" {
			continue
		}
		base := res.Type + "." + res.Name
		if res.Module != "" {
			base = res.Module + "." + base
		}
		for _, in := range res.Instances {
			out = append(out, Resource{
				Address: base + indexSuffix(in.IndexKey),
				Type:    res.Type,
				ID:      in.Attributes.ID,
				ARN:     in.Attributes.ARN,
			})
		}
	}
	return out, nil
}

// indexSuffix turns an index_key into the part Terraform appends to an address.
func indexSuffix(key any) string {
	// A type switch asks "what concrete type is inside this any?". k has that type in each case.
	switch k := key.(type) {
	case float64: // JSON numbers decode to float64 when the target is any, never to int
		return fmt.Sprintf("[%d]", int(k))
	case string:
		return fmt.Sprintf("[%q]", k) // %q adds the quotes: cpu-high -> ["cpu-high"]
	default: // nil: no count or for_each on this block
		return ""
	}
}
