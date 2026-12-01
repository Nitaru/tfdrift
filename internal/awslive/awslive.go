// Package awslive asks AWS which resources carry a tag, through the Resource Groups Tagging API.
//
// One API call covers every service that supports tagging, in one region, so tfdrift does not need a
// separate List call (and a separate IAM permission) per resource type. The cost: resources that cannot be
// tagged, or were created without the tag, are invisible to it. The README lists that as untested ground.
package awslive

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	tagging "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"
	"github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi/types"
)

// TaggedARNs returns the ARN of every resource in the client's region whose tag key has the given value.
//
// client is an interface (GetResourcesAPIClient: "anything with a GetResources method"), not the concrete
// *tagging.Client. Production passes the real client; the test passes a fake that returns canned pages.
// That is how Go code stays testable without mocks frameworks: depend on the smallest interface you use.
func TaggedARNs(ctx context.Context, client tagging.GetResourcesAPIClient, key, value string) ([]string, error) {
	in := &tagging.GetResourcesInput{
		TagFilters: []types.TagFilter{{Key: aws.String(key), Values: []string{value}}},
		// The API returns at most 100 per page. The paginator below follows PaginationToken until it is empty;
		// forgetting pagination is the classic bug that makes a tool work in a demo and miss things in production.
		ResourcesPerPage: aws.Int32(100),
	}
	var arns []string
	p := tagging.NewGetResourcesPaginator(client, in)
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing resources tagged %s=%s: %w", key, value, err)
		}
		for _, m := range page.ResourceTagMappingList {
			arns = append(arns, aws.ToString(m.ResourceARN)) // ToString turns a *string into "" when nil
		}
	}
	return arns, nil
}
