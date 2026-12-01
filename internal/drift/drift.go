// Package drift finds orphans: resources tagged for a project in AWS that no Terraform state accounts for.
package drift

import (
	"sort"
	"strings"

	"github.com/Nitaru/tfdrift/internal/state"
)

// Report is the result of comparing live ARNs with managed resources.
type Report struct {
	Live    int
	Matched int
	Orphans []string // sorted
	Ignored []string // orphans matching an ignore prefix, sorted
}

// Find classifies each live ARN. An ARN is accounted for when a managed resource has:
//   - the same ARN,
//   - an ID equal to the ARN (aws_sns_topic), or
//   - an ID or one of its OtherIDs equal to the ARN's segment after the last "/"
//     (aws_nat_gateway has no arn in state; key pairs and instance volumes are found through OtherIDs).
//
// Segments after ":" are not matched against IDs: names are not unique across resource types.
func Find(managed []state.Resource, live []string, ignore []string) Report {
	known := make(map[string]struct{}, 2*len(managed))
	for _, r := range managed {
		if r.ARN != "" {
			known[r.ARN] = struct{}{}
		}
		if r.ID != "" {
			known[r.ID] = struct{}{}
		}
		for _, id := range r.OtherIDs {
			known[id] = struct{}{}
		}
	}

	rep := Report{Live: len(live)}
	for _, arn := range live {
		switch {
		case isKnown(known, arn):
			rep.Matched++
		case hasAnyPrefix(arn, ignore):
			rep.Ignored = append(rep.Ignored, arn)
		default:
			rep.Orphans = append(rep.Orphans, arn)
		}
	}
	sort.Strings(rep.Orphans)
	sort.Strings(rep.Ignored)
	return rep
}

func isKnown(known map[string]struct{}, arn string) bool {
	if _, ok := known[arn]; ok {
		return true
	}
	if i := strings.LastIndex(arn, "/"); i >= 0 {
		_, ok := known[arn[i+1:]]
		return ok
	}
	return false
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
