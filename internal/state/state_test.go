package state

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParseFixture(t *testing.T) {
	f, err := os.Open("testdata/terraform.tfstate")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	got, err := Parse(f)
	if err != nil {
		t.Fatalf("Parse returned an error: %v", err)
	}

	want := []Resource{
		{Address: "module.network.aws_vpc.this", Type: "aws_vpc", ID: "vpc-0a1b2c3d4e5f60718",
			ARN: "arn:aws:ec2:eu-north-1:123456789012:vpc/vpc-0a1b2c3d4e5f60718"},
		{Address: "module.network.aws_subnet.public[0]", Type: "aws_subnet", ID: "subnet-0aaa1111bbbb22223",
			ARN: "arn:aws:ec2:eu-north-1:123456789012:subnet/subnet-0aaa1111bbbb22223"},
		{Address: "module.network.aws_subnet.public[1]", Type: "aws_subnet", ID: "subnet-0ccc3333dddd44445",
			ARN: "arn:aws:ec2:eu-north-1:123456789012:subnet/subnet-0ccc3333dddd44445"},
		{Address: "module.network.aws_nat_gateway.this[0]", Type: "aws_nat_gateway", ID: "nat-0ced41b06399f722e", ARN: ""},
		{Address: `module.app.aws_cloudwatch_metric_alarm.by_name["cpu-high"]`, Type: "aws_cloudwatch_metric_alarm",
			ID: "tfdemo-cpu-high", ARN: "arn:aws:cloudwatch:eu-north-1:123456789012:alarm:tfdemo-cpu-high"},
		{Address: "aws_sns_topic.alarms", Type: "aws_sns_topic", ID: "arn:aws:sns:eu-north-1:123456789012:tfdemo-alarms",
			ARN: "arn:aws:sns:eu-north-1:123456789012:tfdemo-alarms"},
		{Address: "module.bastion.aws_key_pair.this", Type: "aws_key_pair", ID: "tfdemo-bastion",
			ARN:      "arn:aws:ec2:eu-north-1:123456789012:key-pair/tfdemo-bastion",
			OtherIDs: []string{"key-0932aac3ab68d555f"}},
		{Address: "module.bastion.aws_instance.bastion", Type: "aws_instance", ID: "i-0e715bf0555d2ecde",
			ARN:      "arn:aws:ec2:eu-north-1:123456789012:instance/i-0e715bf0555d2ecde",
			OtherIDs: []string{"vol-0bac40424dccd525e", "vol-0dddeeeeffff00001"}},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse(fixture) returned %d resources:", len(got))
		for _, r := range got {
			t.Errorf("  got  %+v", r)
		}
		for _, r := range want {
			t.Errorf("  want %+v", r)
		}
	}
}

func TestParseSkipsDataSources(t *testing.T) {
	in := `{"version": 4, "resources": [
		{"mode": "data", "type": "aws_ami", "name": "ubuntu", "instances": [{"attributes": {"id": "ami-123"}}]}
	]}`
	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("a data source is not a managed resource, want 0 resources, got %d: %+v", len(got), got)
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"not JSON", `this is not a state file`},
		{"old state format", `{"version": 3, "resources": []}`},
		{"no version at all", `{"resources": []}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Parse(strings.NewReader(c.in)); err == nil {
				t.Errorf("want an error for %s, got none", c.name)
			}
		})
	}
}
