package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

const fixture = "../../internal/state/testdata/terraform.tfstate"

// fakeAWS returns a lister that answers with fixed ARNs, so the CLI is tested end to end without AWS.
func fakeAWS(arns ...string) lister {
	return func(_ context.Context, region, _, _ string) ([]string, string, error) {
		if region == "" {
			region = "eu-north-1"
		}
		return arns, region, nil
	}
}

func TestRunExitCodes(t *testing.T) {
	const vpc = "arn:aws:ec2:eu-north-1:123456789012:vpc/vpc-0a1b2c3d4e5f60718"
	const nat = "arn:aws:ec2:eu-north-1:123456789012:natgateway/nat-0ced41b06399f722e"
	const orphan = "arn:aws:ec2:eu-north-1:123456789012:natgateway/nat-08d059058818131c8"

	cases := []struct {
		name     string
		args     []string
		aws      lister
		wantCode int
		wantOut  string // a substring of stdout
		wantErr  string // a substring of stderr
	}{
		{"clean", []string{"-tag", "Project=demo", fixture}, fakeAWS(vpc, nat), exitClean, "matched 2, orphans 0", ""},
		{"orphan found", []string{"-tag", "Project=demo", fixture}, fakeAWS(vpc, nat, orphan), exitOrphans, "ORPHAN  " + orphan, ""},
		{"orphan ignored", []string{"-tag", "Project=demo", "-ignore", orphan, fixture}, fakeAWS(vpc, orphan), exitClean, "IGNORED " + orphan, ""},
		{"no tag", []string{fixture}, fakeAWS(), exitError, "", "-tag Key=Value is required"},
		{"tag without value", []string{"-tag", "Project", fixture}, fakeAWS(), exitError, "", "-tag Key=Value is required"},
		{"no state file", []string{"-tag", "Project=demo"}, fakeAWS(), exitError, "", "at least one state file"},
		{"missing file", []string{"-tag", "Project=demo", "nope.tfstate"}, fakeAWS(), exitError, "", "nope.tfstate"},
		{"aws error", []string{"-tag", "Project=demo", fixture},
			func(context.Context, string, string, string) ([]string, string, error) {
				return nil, "", errors.New("AccessDeniedException")
			}, exitError, "", "AccessDeniedException"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer // bytes.Buffer is an io.Writer that keeps what was written
			code := run(c.args, strings.NewReader(""), &out, &errOut, c.aws)
			if code != c.wantCode {
				t.Errorf("exit code %d, want %d\nstdout: %s\nstderr: %s", code, c.wantCode, out.String(), errOut.String())
			}
			if !strings.Contains(out.String(), c.wantOut) {
				t.Errorf("stdout %q does not contain %q", out.String(), c.wantOut)
			}
			if !strings.Contains(errOut.String(), c.wantErr) {
				t.Errorf("stderr %q does not contain %q", errOut.String(), c.wantErr)
			}
		})
	}
}

// "-" reads the state from stdin, which is how `terraform state pull | tfdrift ... -` works.
func TestRunReadsStdin(t *testing.T) {
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := run([]string{"-tag", "Project=demo", "-"}, bytes.NewReader(data), &out, &errOut, fakeAWS())
	if code != exitClean || !strings.Contains(out.String(), "6 managed resources in 1 state file") {
		t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}
