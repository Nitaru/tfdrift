// Package state reads a Terraform state file and lists the resources Terraform manages.
package state

import (
	"encoding/json"
	"fmt"
	"io"
)

// Resource is one instance of a managed resource block.
type Resource struct {
	Address string // module.network.aws_subnet.public[0]
	Type    string
	ID      string
	ARN     string // empty for types without an arn attribute, such as aws_nat_gateway
}

type stateFile struct {
	Version   *int       `json:"version"`
	Resources []resource `json:"resources"`
}

type resource struct {
	Module    string     `json:"module"`
	Mode      string     `json:"mode"`
	Type      string     `json:"type"`
	Name      string     `json:"name"`
	Instances []instance `json:"instances"`
}

type instance struct {
	IndexKey   any `json:"index_key"` // number (count), string (for_each) or absent
	Attributes struct {
		ID  string `json:"id"`
		ARN string `json:"arn"`
	} `json:"attributes"`
}

// Parse reads a version 4 state file and returns one Resource per managed instance, in file order.
// Data sources are skipped.
func Parse(r io.Reader) ([]Resource, error) {
	var f stateFile
	if err := json.NewDecoder(r).Decode(&f); err != nil {
		return nil, fmt.Errorf("reading state: %w", err)
	}
	if f.Version == nil {
		return nil, fmt.Errorf("reading state: no \"version\" key, not a Terraform state file")
	}
	if *f.Version != 4 {
		return nil, fmt.Errorf("reading state: format version %d is not supported (want 4)", *f.Version)
	}

	var out []Resource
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

func indexSuffix(key any) string {
	switch k := key.(type) {
	case float64: // encoding/json decodes numbers into any as float64
		return fmt.Sprintf("[%d]", int(k))
	case string:
		return fmt.Sprintf("[%q]", k)
	default:
		return ""
	}
}
