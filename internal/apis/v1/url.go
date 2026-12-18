package v1

import "strings"

// clusterID values that mean "the Rancher-local (management) cluster": there the
// Steve API is served directly under /v1, with no cluster-proxy prefix.
const localCluster = "local"

// resourcePath builds a Steve path for a resource type and optional path segments
// (namespace and/or name). An empty or "local" clusterID targets the
// Rancher-local cluster (/v1/<type>/...); any other id targets a downstream
// cluster through the cluster proxy (/k8s/clusters/<id>/v1/<type>/...). Empty
// segments are skipped, so:
//
//	resourcePath("local", "pod")             -> /v1/pod                  (list)
//	resourcePath("local", "pod", "ns", "p")  -> /v1/pod/ns/p            (namespaced get)
//	resourcePath("local", "namespace", "ns") -> /v1/namespace/ns        (cluster-scoped get)
//	resourcePath("c-abc", "pod")             -> /k8s/clusters/c-abc/v1/pod
func resourcePath(clusterID, resourceType string, segs ...string) string {
	var b strings.Builder
	if clusterID != "" && clusterID != localCluster {
		b.WriteString("/k8s/clusters/")
		b.WriteString(clusterID)
	}
	b.WriteString("/v1/")
	b.WriteString(resourceType)
	for _, s := range segs {
		if s != "" {
			b.WriteByte('/')
			b.WriteString(s)
		}
	}
	return b.String()
}
