package awslive

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	tagging "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"
	"github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi/types"
)

// fakeTagging satisfies tagging.GetResourcesAPIClient. It serves pages[0], then pages[1], ...
// and records every input it received so the test can check what was asked.
type fakeTagging struct {
	pages []*tagging.GetResourcesOutput
	err   error
	calls []*tagging.GetResourcesInput
}

func (f *fakeTagging) GetResources(_ context.Context, in *tagging.GetResourcesInput, _ ...func(*tagging.Options)) (*tagging.GetResourcesOutput, error) {
	f.calls = append(f.calls, in)
	if f.err != nil {
		return nil, f.err
	}
	return f.pages[len(f.calls)-1], nil
}

func page(token string, arns ...string) *tagging.GetResourcesOutput {
	out := &tagging.GetResourcesOutput{PaginationToken: aws.String(token)}
	for _, a := range arns {
		out.ResourceTagMappingList = append(out.ResourceTagMappingList, types.ResourceTagMapping{ResourceARN: aws.String(a)})
	}
	return out
}

func TestTaggedARNsFollowsPages(t *testing.T) {
	f := &fakeTagging{pages: []*tagging.GetResourcesOutput{
		page("next-1", "arn:a", "arn:b"),
		page("", "arn:c"), // an empty token means "last page"
	}}

	got, err := TaggedARNs(context.Background(), f, "Project", "demo")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"arn:a", "arn:b", "arn:c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (resources from every page)", got, want)
	}
	if len(f.calls) != 2 {
		t.Fatalf("want 2 calls, got %d", len(f.calls))
	}
	if tok := aws.ToString(f.calls[1].PaginationToken); tok != "next-1" {
		t.Errorf("second call sent token %q, want the token from page 1", tok)
	}
	tf := f.calls[0].TagFilters
	if len(tf) != 1 || aws.ToString(tf[0].Key) != "Project" || !reflect.DeepEqual(tf[0].Values, []string{"demo"}) {
		t.Errorf("tag filter = %+v, want Project=demo", tf)
	}
}

func TestTaggedARNsReturnsAPIErrors(t *testing.T) {
	denied := errors.New("AccessDeniedException")
	_, err := TaggedARNs(context.Background(), &fakeTagging{err: denied}, "Project", "demo")
	if !errors.Is(err, denied) { // works because the error was wrapped with %w
		t.Errorf("got %v, want an error wrapping %v", err, denied)
	}
}
