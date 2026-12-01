// Package drift compares what Terraform manages with what AWS reports, and finds orphans:
// resources that carry the project's tag in AWS but appear in no state file.
package drift

import (
	"sort"
	"strings"

	"github.com/Nitaru/tfdrift/internal/state"
)

// Report is the result of one comparison.
type Report struct {
	Live    int      // how many tagged ARNs AWS returned
	Matched int      // how many of them a state file accounts for
	Orphans []string // the rest, sorted: in AWS, tagged, but Terraform does not know them
	Ignored []string // orphans that matched an ignore prefix, sorted (reported, but not an error)
}

// Find returns which live ARNs no managed resource accounts for.
//
// A live ARN is accounted for when some state resource has:
//  1. the same ARN, or
//  2. an ID equal to the whole ARN (aws_sns_topic uses its ARN as its ID), or
//  3. an ID equal to the part after the last "/" of the ARN. This covers resources whose state has no "arn"
//     attribute, such as aws_nat_gateway: arn:aws:ec2:eu-north-1:123:natgateway/nat-0abc has ID nat-0abc.
//     Only after a "/": names after a ":" (alarm:my-alarm) are not unique across types, so they could hide an orphan.
//
// Live ARNs that start with any of the ignore prefixes go to Ignored instead of Orphans.
func Find(managed []state.Resource, live []string, ignore []string) Report {
	// A map used as a set: lookup is O(1), so the whole comparison is O(state + live), not O(state * live).
	// struct{} takes no memory; we only care whether a key is present.
	known := make(map[string]struct{}, 2*len(managed))
	for _, r := range managed {
		if r.ARN != "" {
			known[r.ARN] = struct{}{}
		}
		if r.ID != "" {
			known[r.ID] = struct{}{}
		}
	}

	rep := Report{Live: len(live)}
	for _, arn := range live {
		if isKnown(known, arn) {
			rep.Matched++
			continue
		}
		if hasAnyPrefix(arn, ignore) {
			rep.Ignored = append(rep.Ignored, arn)
			continue
		}
		rep.Orphans = append(rep.Orphans, arn)
	}
	// AWS returns ARNs in no promised order; sorting makes the output stable for humans, diffs and tests.
	sort.Strings(rep.Orphans)
	sort.Strings(rep.Ignored)
	return rep
}

func isKnown(known map[string]struct{}, arn string) bool {
	if _, ok := known[arn]; ok { // the "comma ok" form: ok is false when the key is absent
		return true
	}
	if i := strings.LastIndex(arn, "/"); i >= 0 {
		if _, ok := known[arn[i+1:]]; ok { // arn[i+1:] is everything after the last "/"
			return true
		}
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
