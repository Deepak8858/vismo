package managedfields

import (
	"log/slog"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// OwnerChainEntry represents one entry in the ownerReferences chain.
type OwnerChainEntry struct {
	Kind       string
	Name       string
	Namespace  string
	UID        string
	APIVersion string
}

// WalkOwnerChain reads metadata.ownerReferences from obj and returns the chain.
// This is a single-level read - it does not follow references up the cluster.
// Returns nil if no ownerReferences are present.
func WalkOwnerChain(obj *unstructured.Unstructured) []OwnerChainEntry {
	refs := obj.GetOwnerReferences()
	slog.Debug("WalkOwnerChain called",
		"resource", obj.GetKind(),
		"name", obj.GetName(),
		"owner_ref_count", len(refs),
	)
	if len(refs) == 0 {
		slog.Debug("WalkOwnerChain: no ownerReferences present, returning nil")
		return nil
	}
	chain := make([]OwnerChainEntry, 0, len(refs))
	for _, ref := range refs {
		chain = append(chain, OwnerChainEntry{
			Kind:       ref.Kind,
			Name:       ref.Name,
			UID:        string(ref.UID),
			APIVersion: ref.APIVersion,
		})
		slog.Debug("WalkOwnerChain: found owner", "kind", ref.Kind, "name", ref.Name, "api_version", ref.APIVersion)
	}
	slog.Debug("WalkOwnerChain complete", "chain_length", len(chain))
	return chain
}
