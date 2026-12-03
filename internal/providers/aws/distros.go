package aws

// Distro describes a well-known Linux distribution available as an AWS AMI.
// Instead of pinning a per-region AMI ID (which goes stale and differs in every
// region), we resolve the current image at apply time with a `data "aws_ami"`
// block keyed by the publisher's owner account and the image name pattern.
type Distro struct {
	// Name is the human-facing label shown in the create form.
	Name string
	// Owner is the AWS account ID that publishes the image.
	Owner string
	// NamePattern is the `name` filter (globbed) for the aws_ami data source.
	NamePattern string
	// SSHUser is the default login user baked into the image.
	SSHUser string
}

// Distros is the catalog of distributions the TUI can launch via dynamic AMI
// lookup. Owner IDs are the publishers' well-known AWS accounts; patterns match
// the latest build (`most_recent = true` picks the newest).
var Distros = []Distro{
	{
		Name:        "Ubuntu 22.04 LTS",
		Owner:       "099720109477", // Canonical
		NamePattern: "ubuntu/images/hvm-ssd/ubuntu-jammy-22.04-amd64-server-*",
		SSHUser:     "ubuntu",
	},
	{
		Name:        "Ubuntu 24.04 LTS",
		Owner:       "099720109477", // Canonical
		NamePattern: "ubuntu/images/hvm-ssd*/ubuntu-noble-24.04-amd64-server-*",
		SSHUser:     "ubuntu",
	},
	{
		Name:        "RHEL 9",
		Owner:       "309956199498", // Red Hat
		NamePattern: "RHEL-9.*_HVM-*-x86_64-*-Hourly2-GP3",
		SSHUser:     "ec2-user",
	},
	{
		Name:        "Debian 12",
		Owner:       "136693071363", // Debian
		NamePattern: "debian-12-amd64-*",
		SSHUser:     "admin",
	},
	{
		Name:        "Amazon Linux 2023",
		Owner:       "137112412989", // Amazon
		NamePattern: "al2023-ami-2023.*-x86_64",
		SSHUser:     "ec2-user",
	},
	{
		Name:        "SLES 15 SP6",
		Owner:       "013907871322", // SUSE
		NamePattern: "suse-sles-15-sp6-v*-hvm-ssd-x86_64",
		SSHUser:     "ec2-user",
	},
}

// DefaultDistroName is used when neither an AMI override nor a distro is given.
const DefaultDistroName = "Ubuntu 22.04 LTS"

// FindDistro returns the Distro with the given display name.
func FindDistro(name string) (Distro, bool) {
	for _, d := range Distros {
		if d.Name == name {
			return d, true
		}
	}
	return Distro{}, false
}

// DistroNames returns the display names of all known distros, in catalog order.
func DistroNames() []string {
	names := make([]string, 0, len(Distros))
	for _, d := range Distros {
		names = append(names, d.Name)
	}
	return names
}
