// Package rancherimg centralizes the edition- and version-aware choice of the
// Rancher server image and registry.
//
// Rancher Prime renamed the server image "rancher" -> "rancher-server" in 2.16
// and moved Prime content to registry.rancher.com (the 2.16+ Helm chart defaults
// image.repository to rancher/rancher-server and systemDefaultRegistry to
// registry.rancher.com, and deprecated the rancherImage/rancherImageTag values).
// Older Prime releases (<=2.15) continue to live at registry.suse.com/rancher/rancher.
//
// Keeping this logic in one leaf package (no other internal deps) lets every
// install/upgrade path — rke2, k3s, docker, helm upgrade — agree on the mapping.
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

// PrimeHelmImage returns the Helm values for a Prime install/upgrade at the given
// version:
//
//   - rancherImage: the value for the deprecated --set rancherImage flag, or ""
//     when it must be omitted (>=2.16, where the chart's image.repository already
//     selects rancher-server). Callers must only emit --set rancherImage when
//     this is non-empty.
//   - systemDefaultRegistry: the registry to pin via --set systemDefaultRegistry.
//
// <2.16 reproduces today's behavior byte-for-byte (registry.suse.com); >=2.16
// targets the open Prime location (registry.rancher.com).
func PrimeHelmImage(version string) (rancherImage, systemDefaultRegistry string) {
	if AtLeast(version, 2, 16) {
		return "", "registry.rancher.com"
	}
	return "registry.suse.com/rancher/rancher", "registry.suse.com"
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
