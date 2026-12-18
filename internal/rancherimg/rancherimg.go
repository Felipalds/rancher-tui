// Package rancherimg centralizes the version-aware choice of the Rancher Prime
// server image for the Docker (single-node) path, which has no Helm chart to
// default the image name for it.
//
// Rancher Prime renamed the server image "rancher" -> "rancher-server" in 2.16.
// The Helm chart already encodes this per version in its own values.yaml
// (image.repository is rancher/rancher below 2.16 and rancher/rancher-server at
// 2.16+, and systemDefaultRegistry defaults to registry.rancher.com), so the
// Helm install/upgrade paths pass no image/registry override and simply trust
// the chart. Only the Docker path, which runs `docker run <image>` directly,
// needs us to name the image — that is what PrimeDockerImage is for.
package rancherimg

import "strings"

// leadingInt reads the leading run of ASCII digits from s and returns it as an
// int together with whether any digit was found. "16-head" -> (16, true),
// "rc1" -> (0, false).
func leadingInt(s string) (int, bool) {
	n := 0
	found := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
		found = true
	}
	return n, found
}

// parseMajorMinor extracts the major and minor components from a Rancher version
// string, tolerating a leading "v" and any suffix (e.g. "-rc1", "-head",
// "-hotfix-abc.1"). ok is false when no numeric major component is present.
func parseMajorMinor(version string) (major, minor int, ok bool) {
	v := strings.TrimSpace(version)
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return 0, 0, false
	}
	parts := strings.Split(v, ".")
	maj, okMaj := leadingInt(parts[0])
	if !okMaj {
		return 0, 0, false
	}
	min := 0
	if len(parts) > 1 {
		min, _ = leadingInt(parts[1]) // missing/garbage minor defaults to 0
	}
	return maj, min, true
}

// AtLeast reports whether version >= major.minor. An unparseable version returns
// false, which deliberately keeps callers on the conservative (<2.16, legacy)
// code path rather than switching registries on a value we do not understand.
func AtLeast(version string, major, minor int) bool {
	maj, min, ok := parseMajorMinor(version)
	if !ok {
		return false
	}
	if maj != major {
		return maj > major
	}
	return min >= minor
}

// PrimeDockerImage returns the full Prime server image reference for the Docker
// (single-node) path, which has no Helm chart to default the name. imageTag, when
// non-empty, overrides the tag; otherwise "v"+version is used.
func PrimeDockerImage(version, imageTag string) string {
	tag := strings.TrimSpace(imageTag)
	if tag == "" {
		tag = "v" + version
	}
	if AtLeast(version, 2, 16) {
		return "registry.rancher.com/rancher/rancher-server:" + tag
	}
	return "registry.suse.com/rancher/rancher:" + tag
}
