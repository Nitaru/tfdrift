// Package awslive lists tagged resources through the Resource Groups Tagging API.
package awslive

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	tagging "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"
	"github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi/types"
)

// TaggedARNs returns the ARNs of all resources in the client's region tagged key=value.
func TaggedARNs(ctx context.Context, client tagging.GetResourcesAPIClient, key, value string) ([]string, error) {
	in := &tagging.GetResourcesInput{
		TagFilters:       []types.TagFilter{{Key: aws.String(key), Values: []string{value}}},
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
			arns = append(arns, aws.ToString(m.ResourceARN))
		}
	}
	return arns, nil
}
