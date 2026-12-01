// Command tfdrift lists AWS resources that carry a project's tag but appear in no Terraform state file.
//
//	terraform state pull | tfdrift -tag Project=my-project -
//	tfdrift -tag Project=my-project -region eu-north-1 main.tfstate bootstrap.tfstate
//
// Exit status: 0 no orphans, 1 orphans found, 2 usage or runtime error. A CI job can fail on 1.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	tagging "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"

	"github.com/Nitaru/tfdrift/internal/awslive"
	"github.com/Nitaru/tfdrift/internal/drift"
	"github.com/Nitaru/tfdrift/internal/state"
)

const (
	exitClean   = 0
	exitOrphans = 1
	exitError   = 2
)

func main() {
	// main only wires real things (the OS, AWS) into run; everything testable lives in run.
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, awsLister))
}

// lister is what run needs from AWS: "give me the ARNs tagged key=value, and the region you looked in".
// A function type is the lightest possible interface: the test passes a plain func.
type lister func(ctx context.Context, region, key, value string) (arns []string, usedRegion string, err error)

// awsLister is the real lister: credentials and region come from the usual AWS chain
// (environment, ~/.aws/config, SSO, or the OIDC role in CI), unless -region overrides the region.
func awsLister(ctx context.Context, region, key, value string) ([]string, string, error) {
	var opts []func(*config.LoadOptions) error
	if region != "" {
		opts = append(opts, config.WithRegion(region))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, "", fmt.Errorf("loading AWS config: %w", err)
	}
	if cfg.Region == "" {
		return nil, "", fmt.Errorf("no AWS region: pass -region or set AWS_REGION")
	}
	arns, err := awslive.TaggedARNs(ctx, tagging.NewFromConfig(cfg), key, value)
	return arns, cfg.Region, err
}

// stringList is a flag that may be given several times: -ignore a -ignore b.
// Implementing String and Set makes it a flag.Value, so the flag package accepts it.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, list lister) int {
	fs := flag.NewFlagSet("tfdrift", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tag := fs.String("tag", "", "the tag every resource of the project carries, as Key=Value (required)")
	region := fs.String("region", "", "AWS region to check (default: from AWS_REGION or ~/.aws/config)")
	var ignore stringList
	fs.Var(&ignore, "ignore", "ARN prefix to report as ignored instead of orphaned (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: tfdrift -tag Key=Value [-region R] [-ignore ARN-prefix]... STATE_FILE... (- reads stdin)")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitError
	}

	key, value, ok := strings.Cut(*tag, "=")
	if !ok || key == "" || value == "" {
		fmt.Fprintln(stderr, "tfdrift: -tag Key=Value is required")
		fs.Usage()
		return exitError
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "tfdrift: give at least one state file, or - to read `terraform state pull` from stdin")
		fs.Usage()
		return exitError
	}

	// Read every state file first: a typo in a path should fail before we spend an API call.
	var managed []state.Resource
	for _, path := range fs.Args() {
		res, err := readState(path, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "tfdrift: %s: %v\n", path, err)
			return exitError
		}
		managed = append(managed, res...)
	}

	// A deadline, so a hung network call cannot hang a CI job forever.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel() // defer runs when run returns, whichever return that is

	live, usedRegion, err := list(ctx, *region, key, value)
	if err != nil {
		fmt.Fprintf(stderr, "tfdrift: %v\n", err)
		return exitError
	}

	rep := drift.Find(managed, live, ignore)
	fmt.Fprintf(stdout, "%d resources tagged %s=%s in %s, %d managed resources in %d state file(s)\n",
		rep.Live, key, value, usedRegion, len(managed), fs.NArg())
	fmt.Fprintf(stdout, "matched %d, orphans %d, ignored %d\n", rep.Matched, len(rep.Orphans), len(rep.Ignored))
	for _, a := range rep.Ignored {
		fmt.Fprintf(stdout, "IGNORED %s\n", a)
	}
	for _, a := range rep.Orphans {
		fmt.Fprintf(stdout, "ORPHAN  %s\n", a)
	}
	if len(rep.Orphans) > 0 {
		fmt.Fprintln(stdout, "Orphans are not in any state: terraform destroy will not remove them. Import them or delete them.")
		return exitOrphans
	}
	return exitClean
}

func readState(path string, stdin io.Reader) ([]state.Resource, error) {
	if path == "-" {
		return state.Parse(stdin)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return state.Parse(f)
}
