package views

import "github.com/Felipalds/rancher-tui/internal/providers/aws"

// customAMIOption is the sentinel (always last) that reveals the free-text
// AMI ID field.
const customAMIOption = "Custom"

// awsOSImageOptions is the OS Image option set for the AWS path: the known
// distros (whose AMIs are resolved per-region at apply time) plus "Custom" for
// an explicit AMI ID override.
var awsOSImageOptions = append(aws.DistroNames(), customAMIOption)

// applyAWSOSImage restores the OS Image + Custom AMI fields for the AWS path.
func (m *CreateFormModel) applyAWSOSImage() {
	opts := m.awsOSOptions
	if len(opts) == 0 {
		opts = awsOSImageOptions
	}
	m.fields[fieldOSImage].label = "OS Image"
	m.fields[fieldOSImage].options = opts
	if m.fields[fieldOSImage].selected >= len(opts) {
		m.fields[fieldOSImage].selected = 0
	}
	m.fields[fieldCustomAMI].label = "Custom AMI ID"
	m.fields[fieldCustomAMI].input.Placeholder = "ami-xxxxx"
}
