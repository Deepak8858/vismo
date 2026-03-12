package output

import (
	"encoding/json"
	"io"
	"log/slog"
	"time"

	"sigs.k8s.io/yaml"

	"github.com/Veinar/vismo/internal/managedfields"
	"github.com/Veinar/vismo/internal/source"
)

type jsonFieldOwner struct {
	Manager      string     `json:"manager"`
	Operation    string     `json:"operation"`
	Time         *time.Time `json:"time,omitempty"`
	APIVersion   string     `json:"apiVersion,omitempty"`
	HasTimestamp bool       `json:"hasTimestamp"`
}

type jsonFieldTrace struct {
	FieldPath  string           `json:"fieldPath"`
	FinalValue interface{}      `json:"finalValue"`
	Owners     []jsonFieldOwner `json:"owners"`
	Note       string           `json:"note,omitempty"`
}

type jsonSource struct {
	Type    source.SourceType `json:"type"`
	Name    string            `json:"name,omitempty"`
	Version string            `json:"version,omitempty"`
	Details map[string]string `json:"details,omitempty"`
}

type jsonBlameEntry struct {
	FieldPath string          `json:"fieldPath"`
	Owner     *jsonFieldOwner `json:"owner,omitempty"`
	HasOwner  bool            `json:"hasOwner"`
}

type jsonOwnerChainEntry struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Namespace  string `json:"namespace,omitempty"`
	UID        string `json:"uid"`
	APIVersion string `json:"apiVersion"`
}

type jsonDiffApplied struct {
	Added   []string        `json:"added,omitempty"`
	Changed []jsonDiffEntry `json:"changed,omitempty"`
	Removed []string        `json:"removed,omitempty"`
	Note    string          `json:"note,omitempty"`
}

type jsonDiffEntry struct {
	FieldPath    string      `json:"fieldPath"`
	LiveValue    interface{} `json:"liveValue"`
	AppliedValue interface{} `json:"appliedValue"`
}

type jsonOutput struct {
	Resource    interface{}           `json:"resource,omitempty"`
	Items       []ResourceListItem    `json:"items,omitempty"`
	Sources     []jsonSource          `json:"sources,omitempty"`
	FieldTrace  *jsonFieldTrace       `json:"fieldTrace,omitempty"`
	Blame       []jsonBlameEntry      `json:"blame,omitempty"`
	Age         string                `json:"age,omitempty"`
	Note        string                `json:"note,omitempty"`
	OwnerChain  []jsonOwnerChainEntry `json:"ownerChain,omitempty"`
	DiffApplied *jsonDiffApplied      `json:"diffApplied,omitempty"`
}

// JSONFormatter collects output sections and writes a single JSON object on Flush.
type JSONFormatter struct {
	w   io.Writer
	out jsonOutput
}

// NewJSONFormatter creates a JSONFormatter writing to w.
func NewJSONFormatter(w io.Writer) *JSONFormatter {
	return &JSONFormatter{w: w}
}

// Flush writes the accumulated output as indented JSON. Call it (typically via defer) after all
// Render* calls are done.
func (f *JSONFormatter) Flush() {
	slog.Debug("JSONFormatter.Flush called, writing JSON output")
	enc := json.NewEncoder(f.w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(f.out)
}

// RenderResource stores the resource YAML converted to a JSON object.
func (f *JSONFormatter) RenderResource(yamlBytes []byte) {
	slog.Debug("JSONFormatter.RenderResource called", "bytes", len(yamlBytes))
	jsonBytes, err := yaml.YAMLToJSON(yamlBytes)
	if err != nil {
		slog.Debug("JSONFormatter.RenderResource: YAML-to-JSON conversion failed, storing raw string", "err", err)
		f.out.Resource = string(yamlBytes)
		return
	}
	f.out.Resource = json.RawMessage(jsonBytes)
}

// RenderSources stores detected sources.
func (f *JSONFormatter) RenderSources(result *source.AnalysisResult) {
	slog.Debug("JSONFormatter.RenderSources called", "sources_count", len(result.Sources))
	sources := make([]jsonSource, 0, len(result.Sources))
	for _, s := range result.Sources {
		sources = append(sources, jsonSource{
			Type:    s.Type,
			Name:    s.Name,
			Version: s.Version,
			Details: s.Details,
		})
	}
	f.out.Sources = sources
}

func toJSONFieldOwner(o managedfields.FieldOwner) jsonFieldOwner {
	jo := jsonFieldOwner{
		Manager:      o.Manager,
		Operation:    o.Operation,
		APIVersion:   o.APIVersion,
		HasTimestamp: o.HasTimestamp,
	}
	if o.HasTimestamp {
		t := o.Time
		jo.Time = &t
	}
	return jo
}

// RenderFieldTrace stores the ownership trace for a single field.
func (f *JSONFormatter) RenderFieldTrace(trace *managedfields.FieldTrace) {
	slog.Debug("JSONFormatter.RenderFieldTrace called",
		"field", trace.FieldPath,
		"owners", len(trace.Owners),
		"has_note", trace.Note != "",
	)
	owners := make([]jsonFieldOwner, 0, len(trace.Owners))
	for _, o := range trace.Owners {
		owners = append(owners, toJSONFieldOwner(o))
	}
	f.out.FieldTrace = &jsonFieldTrace{
		FieldPath:  trace.FieldPath,
		FinalValue: trace.FinalValue,
		Owners:     owners,
		Note:       trace.Note,
	}
}

// RenderResourceList stores a list of resources.
func (f *JSONFormatter) RenderResourceList(items []ResourceListItem, showNamespace bool) {
	slog.Debug("JSONFormatter.RenderResourceList called", "items_count", len(items), "show_namespace", showNamespace)
	f.out.Items = items
}

// RenderBlame stores field-by-field ownership data. The outputFmt parameter is ignored for JSON;
// the full blame slice is always serialised.
func (f *JSONFormatter) RenderBlame(blames []managedfields.FieldBlame, objData map[string]interface{}, meta ResourceMeta, note string, outputFmt string) {
	slog.Debug("JSONFormatter.RenderBlame called",
		"fields", len(blames),
		"has_note", note != "",
	)

	// Compute age
	age := "unknown"
	if !meta.CreationTimestamp.IsZero() {
		age = formatAge(time.Since(meta.CreationTimestamp))
	}
	slog.Debug("JSONFormatter.RenderBlame: resource age computed", "age", age, "creation_timestamp", meta.CreationTimestamp)
	f.out.Age = age

	result := make([]jsonBlameEntry, 0, len(blames))
	for _, b := range blames {
		entry := jsonBlameEntry{
			FieldPath: b.FieldPath,
			HasOwner:  b.HasOwner,
		}
		if b.HasOwner {
			jo := toJSONFieldOwner(b.Owner)
			entry.Owner = &jo
		}
		result = append(result, entry)
	}
	f.out.Blame = result
	if note != "" {
		f.out.Note = note
	}
}

// RenderOwnerChain stores the ownerReferences chain.
func (f *JSONFormatter) RenderOwnerChain(chain []managedfields.OwnerChainEntry, subjectKind, subjectName string) {
	slog.Debug("JSONFormatter.RenderOwnerChain called",
		"subject_kind", subjectKind,
		"subject_name", subjectName,
		"count", len(chain),
	)
	entries := make([]jsonOwnerChainEntry, 0, len(chain))
	for _, e := range chain {
		entries = append(entries, jsonOwnerChainEntry{
			Kind:       e.Kind,
			Name:       e.Name,
			Namespace:  e.Namespace,
			UID:        e.UID,
			APIVersion: e.APIVersion,
		})
	}
	f.out.OwnerChain = entries
}

// RenderDiffApplied stores the diff between live state and last-applied-configuration.
func (f *JSONFormatter) RenderDiffApplied(result *managedfields.DiffAppliedResult, note string) {
	slog.Debug("JSONFormatter.RenderDiffApplied called", "has_result", result != nil, "note", note)
	if note != "" {
		slog.Debug("JSONFormatter.RenderDiffApplied: note path taken", "note", note)
		f.out.DiffApplied = &jsonDiffApplied{Note: note}
		return
	}
	if result == nil {
		slog.Debug("JSONFormatter.RenderDiffApplied: no result (annotation absent)")
		f.out.DiffApplied = &jsonDiffApplied{Note: "last-applied-configuration annotation not found"}
		return
	}
	slog.Debug("JSONFormatter.RenderDiffApplied: storing diff",
		"added", len(result.Added),
		"changed", len(result.Changed),
		"removed", len(result.Removed),
	)
	d := &jsonDiffApplied{
		Added:   result.Added,
		Removed: result.Removed,
	}
	for _, c := range result.Changed {
		d.Changed = append(d.Changed, jsonDiffEntry{
			FieldPath:    c.FieldPath,
			LiveValue:    c.LiveValue,
			AppliedValue: c.AppliedValue,
		})
	}
	f.out.DiffApplied = d
}
