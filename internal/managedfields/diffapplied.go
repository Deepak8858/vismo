package managedfields

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// DiffEntry holds a field path with both its live and last-applied values.
type DiffEntry struct {
	FieldPath    string
	LiveValue    interface{}
	AppliedValue interface{}
}

// DiffAppliedResult contains the computed diff between live state and last-applied.
type DiffAppliedResult struct {
	Added   []string    // paths in live but not in last-applied
	Changed []DiffEntry // paths where values differ
	Removed []string    // paths in last-applied but not in live
}

// DiffApplied computes the diff between the live object and the
// kubectl.kubernetes.io/last-applied-configuration annotation.
// Returns nil, nil when the annotation is absent.
func DiffApplied(obj *unstructured.Unstructured) (*DiffAppliedResult, error) {
	slog.Debug("DiffApplied called",
		"resource", obj.GetKind(),
		"name", obj.GetName(),
		"namespace", obj.GetNamespace(),
	)
	annotations := obj.GetAnnotations()
	lastAppliedJSON, ok := annotations["kubectl.kubernetes.io/last-applied-configuration"]
	if !ok {
		slog.Debug("DiffApplied: last-applied-configuration annotation not found")
		return nil, nil
	}
	slog.Debug("DiffApplied: annotation found, unmarshalling", "bytes", len(lastAppliedJSON))

	var lastApplied map[string]interface{}
	if err := json.Unmarshal([]byte(lastAppliedJSON), &lastApplied); err != nil {
		return nil, fmt.Errorf("unmarshal last-applied-configuration: %w", err)
	}
	slog.Debug("DiffApplied: flattening live object and last-applied map")

	liveFlat := flattenObjectMap(obj.Object, "")
	appliedFlat := flattenObjectMap(lastApplied, "")

	result := &DiffAppliedResult{}

	for path, liveVal := range liveFlat {
		if appliedVal, exists := appliedFlat[path]; exists {
			if fmt.Sprintf("%v", liveVal) != fmt.Sprintf("%v", appliedVal) {
				result.Changed = append(result.Changed, DiffEntry{
					FieldPath:    path,
					LiveValue:    liveVal,
					AppliedValue: appliedVal,
				})
			}
		} else {
			result.Added = append(result.Added, path)
		}
	}

	for path := range appliedFlat {
		if _, exists := liveFlat[path]; !exists {
			result.Removed = append(result.Removed, path)
		}
	}

	slog.Debug("DiffApplied complete",
		"added", len(result.Added),
		"changed", len(result.Changed),
		"removed", len(result.Removed),
	)
	return result, nil
}

// flattenObjectMap recursively flattens a nested map to dot-separated paths.
// Array items are keyed by a [name=x] discriminator when a "name" field is present,
// matching the same convention used by collectAllPaths for fieldsV1.
func flattenObjectMap(m map[string]interface{}, prefix string) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range m {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		switch tv := v.(type) {
		case map[string]interface{}:
			for sp, sv := range flattenObjectMap(tv, path) {
				result[sp] = sv
			}
		case []interface{}:
			slog.Debug("flattenObjectMap: entering array", "path", path, "items", len(tv))
			for _, item := range tv {
				itemMap, ok := item.(map[string]interface{})
				if !ok {
					// scalar slice - treat whole slice as a leaf
					slog.Debug("flattenObjectMap: scalar array, treating as leaf", "path", path)
					result[path] = tv
					break
				}
				itemPrefix := path
				if name, ok := itemMap["name"].(string); ok {
					itemPrefix = path + "[name=" + name + "]"
					slog.Debug("flattenObjectMap: array item with name discriminator", "prefix", itemPrefix)
				} else {
					slog.Debug("flattenObjectMap: array item without name discriminator, using parent path", "path", path)
				}
				for sp, sv := range flattenObjectMap(itemMap, itemPrefix) {
					result[sp] = sv
				}
			}
		default:
			result[path] = tv
		}
	}
	return result
}
