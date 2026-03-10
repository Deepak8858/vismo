package managedfields

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// BlameResource returns a field-by-field ownership map for obj derived from
// metadata.managedFields. Each unique field path found across all managedFields
// entries is attributed to the manager with the most recent timestamp.
//
// Returns nil, nil when managedFields is empty - the caller should print a
// friendly message in that case.
func BlameResource(obj *unstructured.Unstructured) ([]FieldBlame, error) {
	slog.Debug("BlameResource called",
		"resource", obj.GetKind(),
		"name", obj.GetName(),
		"namespace", obj.GetNamespace(),
	)

	mf := obj.GetManagedFields()
	slog.Debug("inspecting managedFields for blame", "entry_count", len(mf))

	if len(mf) == 0 {
		slog.Info("managedFields is empty - blame unavailable",
			"resource", obj.GetName(),
			"hint", "cluster may have been created with --server-side-apply disabled",
		)
		return nil, nil
	}

	// pathOwners accumulates every manager that claims a given field path.
	pathOwners := make(map[string][]FieldOwner)

	for i, entry := range mf {
		slog.Debug("processing managedFields entry",
			"index", i,
			"manager", entry.Manager,
			"operation", entry.Operation,
			"api_version", entry.APIVersion,
			"time", entry.Time,
			"has_fieldsV1", entry.FieldsV1 != nil,
		)

		if entry.FieldsV1 == nil {
			slog.Debug("skipping managedFields entry - FieldsV1 is nil", "manager", entry.Manager)
			continue
		}

		var fieldsMap map[string]interface{}
		if err := json.Unmarshal(entry.FieldsV1.Raw, &fieldsMap); err != nil {
			return nil, fmt.Errorf("unmarshal fieldsV1 for manager %q: %w", entry.Manager, err)
		}

		paths := collectAllPaths(fieldsMap, "")
		slog.Debug("paths collected from fieldsV1", "manager", entry.Manager, "path_count", len(paths))

		var t time.Time
		if entry.Time != nil {
			t = entry.Time.Time
		}
		owner := FieldOwner{
			Manager:    entry.Manager,
			Operation:  string(entry.Operation),
			Time:       t,
			APIVersion: entry.APIVersion,
		}
		for _, p := range paths {
			pathOwners[p] = append(pathOwners[p], owner)
		}
	}

	slog.Debug("building blame list", "unique_paths", len(pathOwners))

	blames := make([]FieldBlame, 0, len(pathOwners))
	for path, owners := range pathOwners {
		sort.Slice(owners, func(i, j int) bool {
			return owners[i].Time.After(owners[j].Time)
		})
		fb := FieldBlame{FieldPath: path}
		if len(owners) > 0 {
			fb.Owner = owners[0]
			fb.HasOwner = true
			slog.Debug("blame resolved",
				"path", path,
				"final_owner", owners[0].Manager,
				"operation", owners[0].Operation,
				"timestamp", owners[0].Time,
				"contenders", len(owners),
			)
		} else {
			slog.Debug("blame path has no owner", "path", path)
		}
		blames = append(blames, fb)
	}

	sort.Slice(blames, func(i, j int) bool {
		return blames[i].FieldPath < blames[j].FieldPath
	})

	slog.Debug("BlameResource complete",
		"resource", obj.GetName(),
		"total_fields", len(blames),
	)
	return blames, nil
}

// collectAllPaths recursively walks a decoded fieldsV1 JSON map and returns
// all leaf field paths in dot-separated notation. Array discriminator keys
// (k:) are converted to readable bracket segments, e.g. [name=api].
func collectAllPaths(m map[string]interface{}, prefix string) []string {
	seen := make(map[string]struct{})
	var walk func(m map[string]interface{}, prefix string)
	walk = func(m map[string]interface{}, prefix string) {
		for key, val := range m {
			switch {
			case strings.HasPrefix(key, "f:"):
				fieldName := key[2:]
				path := fieldName
				if prefix != "" {
					path = prefix + "." + fieldName
				}
				sub, ok := val.(map[string]interface{})
				if !ok || len(sub) == 0 {
					slog.Debug("collectAllPaths: leaf field (empty map or scalar)", "path", path)
					seen[path] = struct{}{}
					continue
				}
				// Check whether the sub-map has navigable children.
				hasNav := false
				for k := range sub {
					if strings.HasPrefix(k, "f:") || strings.HasPrefix(k, "k:") {
						hasNav = true
						break
					}
				}
				if !hasNav {
					slog.Debug("collectAllPaths: leaf field (no navigable children)", "path", path)
					seen[path] = struct{}{}
				} else {
					walk(sub, path)
				}
			case strings.HasPrefix(key, "k:"):
				bracket := kKeyToBracket(key[2:])
				path := bracket
				if prefix != "" {
					path = prefix + bracket
				}
				slog.Debug("collectAllPaths: array discriminator", "key", key, "bracket", bracket, "path", path)
				sub, ok := val.(map[string]interface{})
				if ok {
					walk(sub, path)
				} else {
					seen[path] = struct{}{}
				}
			}
		}
	}
	walk(m, prefix)

	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	return paths
}

// kKeyToBracket converts a fieldsV1 k: JSON discriminator to a readable
// bracket notation, e.g. `{"name":"api"}` → `[name=api]`.
func kKeyToBracket(jsonStr string) string {
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &m); err != nil {
		return "[" + jsonStr + "]"
	}
	parts := make([]string, 0, len(m))
	for k, v := range m {
		parts = append(parts, fmt.Sprintf("%s=%v", k, v))
	}
	sort.Strings(parts)
	return "[" + strings.Join(parts, ",") + "]"
}
