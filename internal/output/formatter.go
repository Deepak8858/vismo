package output

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"sort"
	"strings"

	"github.com/Veinar/vismo/internal/managedfields"
	"github.com/Veinar/vismo/internal/source"
)

// ResourceListItem represents a resource in a list output.
type ResourceListItem struct {
	Namespace string
	Name      string
}

// Formatter renders vismo output sections.
type Formatter interface {
	RenderResource(yaml []byte)
	RenderSources(result *source.AnalysisResult)
	RenderFieldTrace(trace *managedfields.FieldTrace)
	RenderResourceList(items []ResourceListItem, showNamespace bool)
	RenderBlame(blames []managedfields.FieldBlame, objData map[string]interface{}, note string, outputFmt string)
}

// TextFormatter renders human-readable text with optional ANSI colouring when stdout is a TTY.
type TextFormatter struct {
	w     io.Writer
	isTTY bool
}

// NewTextFormatter creates a TextFormatter writing to w.
func NewTextFormatter(w io.Writer) *TextFormatter {
	tty := false
	if f, ok := w.(*os.File); ok {
		fi, err := f.Stat()
		if err == nil {
			tty = (fi.Mode() & os.ModeCharDevice) != 0
		}
	}
	return &TextFormatter{w: w, isTTY: tty}
}

func (f *TextFormatter) header(title string) {
	if f.isTTY {
		fmt.Fprintf(f.w, "\033[1;36m─── %s ───\033[0m\n", title)
	} else {
		fmt.Fprintf(f.w, "--- %s ---\n", title)
	}
}

// RenderResource prints raw YAML of the resource.
func (f *TextFormatter) RenderResource(yaml []byte) {
	f.header("Resource YAML")
	f.w.Write(yaml) //nolint:errcheck
	fmt.Fprintln(f.w)
}

// RenderSources prints the detected source tools.
func (f *TextFormatter) RenderSources(result *source.AnalysisResult) {
	f.header("Detected Sources")
	if len(result.Sources) == 0 {
		fmt.Fprintln(f.w, "  (no sources detected)")
		return
	}
	for i, s := range result.Sources {
		fmt.Fprintf(f.w, "  %d. Type: %s\n", i+1, s.Type)
		if s.Name != "" {
			fmt.Fprintf(f.w, "     Name: %s\n", s.Name)
		}
		if s.Version != "" {
			fmt.Fprintf(f.w, "     Version: %s\n", s.Version)
		}
		for k, v := range s.Details {
			fmt.Fprintf(f.w, "     %s: %s\n", k, v)
		}
	}
	fmt.Fprintln(f.w)
}

// RenderFieldTrace prints the managedFields ownership trace.
func (f *TextFormatter) RenderFieldTrace(trace *managedfields.FieldTrace) {
	slog.Debug("RenderFieldTrace called",
		"field", trace.FieldPath,
		"owners", len(trace.Owners),
		"has_note", trace.Note != "",
		"tty", f.isTTY,
	)

	f.header("Field Ownership Trace")
	fmt.Fprintf(f.w, "Field: %s\n", trace.FieldPath)
	if trace.FinalValue != nil {
		fmt.Fprintf(f.w, "Final Value: %v\n", trace.FinalValue)
	} else {
		fmt.Fprintln(f.w, "Final Value: (not set)")
	}
	fmt.Fprintln(f.w)

	if trace.Note != "" {
		slog.Debug("RenderFieldTrace: note path taken, skipping owner list", "note", trace.Note)
		fmt.Fprintf(f.w, "Note: %s\n", trace.Note)
		return
	}

	fmt.Fprintln(f.w, "Ownership Trace (based on managedFields):")
	for i, o := range trace.Owners {
		color := ColorForManager(o.Manager)
		slog.Debug("RenderFieldTrace: rendering owner",
			"index", i,
			"manager", o.Manager,
			"operation", o.Operation,
			"color_applied", f.isTTY && color != "",
		)
		managerLabel := o.Manager
		if f.isTTY && color != "" {
			managerLabel = color + o.Manager + ColorReset
		}
		fmt.Fprintf(f.w, "%d. Manager: '%s'\n", i+1, managerLabel)
		fmt.Fprintf(f.w, "   Operation: %s\n", o.Operation)
		if !o.Time.IsZero() {
			fmt.Fprintf(f.w, "   Timestamp: %s\n", o.Time.Format("2006-01-02T15:04:05Z"))
		} else if !o.HasTimestamp {
			fmt.Fprintln(f.w, "   Timestamp: (none - sort order may be unreliable)")
		}
		if o.APIVersion != "" {
			fmt.Fprintf(f.w, "   APIVersion: %s\n", o.APIVersion)
		}
		if i == 0 {
			fmt.Fprintln(f.w, "   (This is the final owner of the value)")
		}
		fmt.Fprintln(f.w)
	}
}

// RenderBlame prints a field-by-field ownership map derived from managedFields.
// outputFmt is "table" (default) or "annotated".
// note is printed instead of the table/tree when managedFields is empty.
func (f *TextFormatter) RenderBlame(blames []managedfields.FieldBlame, objData map[string]interface{}, note string, outputFmt string) {
	slog.Debug("RenderBlame called",
		"fields", len(blames),
		"has_note", note != "",
		"output_fmt", outputFmt,
		"tty", f.isTTY,
	)

	if outputFmt == "annotated" {
		f.header("Field Blame (annotated)")
	} else {
		f.header("Field Blame")
	}
	fmt.Fprintln(f.w)

	if note != "" {
		slog.Debug("RenderBlame: note path taken, skipping output", "note", note)
		fmt.Fprintf(f.w, "Note: %s\n", note)
		return
	}

	if outputFmt == "annotated" {
		slog.Debug("RenderBlame: rendering annotated tree", "blame_map_size", len(blames))
		blameMap := make(map[string]managedfields.FieldBlame, len(blames))
		for _, b := range blames {
			blameMap[b.FieldPath] = b
		}
		f.renderAnnotated(objData, blameMap, "", 0)
		return
	}

	// Table mode - compute column widths first.
	const (
		hField     = "FIELD"
		hManager   = "MANAGER"
		hOperation = "OPERATION"
		hTimestamp = "TIMESTAMP"
	)
	wField, wManager, wOp := len(hField), len(hManager), len(hOperation)
	for _, b := range blames {
		if l := len(b.FieldPath); l > wField {
			wField = l
		}
		manager := b.Owner.Manager
		if !b.HasOwner {
			manager = "(unowned)"
		}
		if l := len(manager); l > wManager {
			wManager = l
		}
		if l := len(b.Owner.Operation); l > wOp {
			wOp = l
		}
	}
	slog.Debug("RenderBlame: column widths computed",
		"w_field", wField,
		"w_manager", wManager,
		"w_operation", wOp,
	)

	rowFmt := fmt.Sprintf("%%-%ds  %%-%ds  %%-%ds  %%s\n", wField, wManager, wOp)
	fmt.Fprintf(f.w, rowFmt, hField, hManager, hOperation, hTimestamp)
	fmt.Fprintln(f.w)

	for _, b := range blames {
		manager := b.Owner.Manager
		ts := ""
		op := b.Owner.Operation
		if !b.HasOwner {
			manager = "(unowned)"
		} else if !b.Owner.Time.IsZero() {
			ts = b.Owner.Time.Format("2006-01-02T15:04:05Z")
		} else if !b.Owner.HasTimestamp {
			ts = "(no timestamp)"
		}

		color := ColorForManager(manager)
		slog.Debug("RenderBlame: rendering row",
			"field", b.FieldPath,
			"manager", manager,
			"has_owner", b.HasOwner,
			"color_applied", f.isTTY && color != "",
		)
		if f.isTTY && color != "" {
			fmt.Fprintf(f.w, fmt.Sprintf("%%-%ds  %s%%-%ds%s  %%-%ds  %%s\n", wField, color, wManager, ColorReset, wOp),
				b.FieldPath, manager, op, ts)
			continue
		}
		fmt.Fprintf(f.w, rowFmt, b.FieldPath, manager, op, ts)
	}
}

// renderAnnotated recursively walks objData and prints a YAML-like tree with
// inline blame comments on leaf values.
func (f *TextFormatter) renderAnnotated(obj map[string]interface{}, blameMap map[string]managedfields.FieldBlame, prefix string, depth int) {
	indent := strings.Repeat("  ", depth)

	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		v := obj[k]
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}

		switch tv := v.(type) {
		case map[string]interface{}:
			fmt.Fprintf(f.w, "%s%s:\n", indent, k)
			f.renderAnnotated(tv, blameMap, path, depth+1)

		case []interface{}:
			fmt.Fprintf(f.w, "%s%s:\n", indent, k)
			for _, item := range tv {
				itemMap, ok := item.(map[string]interface{})
				if !ok {
					fmt.Fprintf(f.w, "%s  - %v\n", indent, item)
					continue
				}
				// Use the "name" field as the k: discriminator when available.
				itemPrefix := path
				if name, ok := itemMap["name"].(string); ok {
					itemPrefix = path + "[name=" + name + "]"
				}
				fmt.Fprintf(f.w, "%s  -\n", indent)
				f.renderAnnotated(itemMap, blameMap, itemPrefix, depth+2)
			}

		default:
			annotation := ""
			if b, ok := blameMap[path]; ok && b.HasOwner {
				ts := ""
				if !b.Owner.Time.IsZero() {
					ts = b.Owner.Time.Format("2006-01-02T15:04:05Z")
				}
				annotation = fmt.Sprintf("  # %s • %s • %s", b.Owner.Manager, b.Owner.Operation, ts)
			}
			fmt.Fprintf(f.w, "%s%s: %v%s\n", indent, k, tv, annotation)
		}
	}
}

// RenderResourceList prints a list of resources with optional colored namespace prefixes.
// When showNamespace is true and stdout is a TTY, namespaces are colored for visual distinction.
func (f *TextFormatter) RenderResourceList(items []ResourceListItem, showNamespace bool) {
	for _, item := range items {
		if showNamespace && item.Namespace != "" {
			if f.isTTY {
				color := ColorForNamespace(item.Namespace)
				fmt.Fprintf(f.w, "%s%s%s/%s\n", color, item.Namespace, ColorReset, item.Name)
			} else {
				fmt.Fprintf(f.w, "%s/%s\n", item.Namespace, item.Name)
			}
		} else {
			fmt.Fprintln(f.w, item.Name)
		}
	}
}
