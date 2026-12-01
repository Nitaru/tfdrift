package drift

import (
	"reflect"
	"testing"

	"github.com/Nitaru/tfdrift/internal/state"
)

const acct = "arn:aws:ec2:eu-north-1:123456789012:"

func TestFind(t *testing.T) {
	managed := []state.Resource{
		{Address: "module.network.aws_vpc.this", ID: "vpc-1", ARN: acct + "vpc/vpc-1"},
		{Address: "module.network.aws_nat_gateway.this[0]", ID: "nat-1", ARN: ""}, // no arn in state
		{Address: "aws_sns_topic.alarms", ID: "arn:aws:sns:eu-north-1:123456789012:alarms", ARN: ""},
		{Address: "aws_cloudwatch_metric_alarm.cpu", ID: "cpu-high",
			ARN: "arn:aws:cloudwatch:eu-north-1:123456789012:alarm:cpu-high"},
		{Address: "aws_key_pair.this", ID: "bastion", ARN: acct + "key-pair/bastion", OtherIDs: []string{"key-1"}},
		{Address: "aws_instance.bastion", ID: "i-1", ARN: acct + "instance/i-1", OtherIDs: []string{"vol-1"}},
	}

	cases := []struct {
		name   string
		live   []string
		ignore []string
		want   Report
	}{
		{
			name: "nothing in AWS",
			live: nil,
			want: Report{},
		},
		{
			name: "matched by arn",
			live: []string{acct + "vpc/vpc-1"},
			want: Report{Live: 1, Matched: 1},
		},
		{
			name: "nat gateway matched by id after the slash",
			live: []string{acct + "natgateway/nat-1"},
			want: Report{Live: 1, Matched: 1},
		},
		{
			name: "sns topic whose id is its arn",
			live: []string{"arn:aws:sns:eu-north-1:123456789012:alarms"},
			want: Report{Live: 1, Matched: 1},
		},
		{
			// An interrupted apply created a NAT gateway that never reached the state.
			name: "orphaned nat gateway",
			live: []string{acct + "natgateway/nat-1", acct + "natgateway/nat-08d059058818131c8"},
			want: Report{Live: 2, Matched: 1, Orphans: []string{acct + "natgateway/nat-08d059058818131c8"}},
		},
		{
			name: "name after a colon is not matched against ids",
			live: []string{"arn:aws:sns:eu-north-1:123456789012:cpu-high"},
			want: Report{Live: 1, Orphans: []string{"arn:aws:sns:eu-north-1:123456789012:cpu-high"}},
		},
		{
			// The state arn uses the key name; AWS lists the key pair under its key-... ID.
			name: "key pair matched by key_pair_id",
			live: []string{acct + "key-pair/key-1"},
			want: Report{Live: 1, Matched: 1},
		},
		{
			name: "instance root volume matched through the instance",
			live: []string{acct + "volume/vol-1"},
			want: Report{Live: 1, Matched: 1},
		},
		{
			name: "orphans come back sorted",
			live: []string{acct + "subnet/subnet-b", acct + "subnet/subnet-a"},
			want: Report{Live: 2, Orphans: []string{acct + "subnet/subnet-a", acct + "subnet/subnet-b"}},
		},
		{
			name:   "ignored prefix is reported separately",
			live:   []string{acct + "network-interface/eni-1", acct + "subnet/subnet-x"},
			ignore: []string{acct + "network-interface/"},
			want: Report{Live: 2, Orphans: []string{acct + "subnet/subnet-x"},
				Ignored: []string{acct + "network-interface/eni-1"}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Find(managed, c.live, c.ignore)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("\n got  %+v\n want %+v", got, c.want)
			}
		})
	}
}

func TestFindAcrossStates(t *testing.T) {
	main := []state.Resource{{ID: "vpc-1", ARN: acct + "vpc/vpc-1"}}
	bootstrap := []state.Resource{{ID: "tfstate-bucket", ARN: "arn:aws:s3:::tfstate-bucket"}}
	got := Find(append(main, bootstrap...), []string{acct + "vpc/vpc-1", "arn:aws:s3:::tfstate-bucket"}, nil)
	if len(got.Orphans) != 0 || got.Matched != 2 {
		t.Errorf("got %+v, want both matched", got)
	}
}
