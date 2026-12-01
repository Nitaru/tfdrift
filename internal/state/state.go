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

	// OtherIDs are IDs AWS uses in ARNs that id and arn do not cover: aws_key_pair's key_pair_id
	// (its state arn uses the key name), and the volumes an aws_instance creates and tags.
	OtherIDs []string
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
	IndexKey   any            `json:"index_key"` // number (count), string (for_each) or absent
	Attributes map[string]any `json:"attributes"`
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
				Address:  base + indexSuffix(in.IndexKey),
				Type:     res.Type,
				ID:       str(in.Attributes["id"]),
				ARN:      str(in.Attributes["arn"]),
				OtherIDs: otherIDs(res.Type, in.Attributes),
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

func otherIDs(typ string, attrs map[string]any) []string {
	var ids []string
	switch typ {
	case "aws_key_pair":
		if id := str(attrs["key_pair_id"]); id != "" {
			ids = append(ids, id)
		}
	case "aws_instance":
		for _, key := range []string{"root_block_device", "ebs_block_device"} {
			devices, _ := attrs[key].([]any)
			for _, d := range devices {
				dev, _ := d.(map[string]any)
				if id := str(dev["volume_id"]); id != "" {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
