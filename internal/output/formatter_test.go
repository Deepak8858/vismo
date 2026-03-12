package output_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Veinar/vismo/internal/managedfields"
	"github.com/Veinar/vismo/internal/output"
	"github.com/Veinar/vismo/internal/source"
)

func newFormatter() (*output.TextFormatter, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return output.NewTextFormatter(buf), buf
}

func TestRenderResource(t *testing.T) {
	f, buf := newFormatter()
	f.RenderResource([]byte("apiVersion: apps/v1\n"))
	if !strings.Contains(buf.String(), "apiVersion: apps/v1") {
		t.Errorf("resource YAML not in output: %s", buf.String())
	}
}

func TestRenderSources_NoSources(t *testing.T) {
	f, buf := newFormatter()
	f.RenderSources(&source.AnalysisResult{})
	if !strings.Contains(buf.String(), "no sources detected") {
		t.Errorf("expected no-sources message, got: %s", buf.String())
	}
}

func TestRenderSources_WithSources(t *testing.T) {
	f, buf := newFormatter()
	f.RenderSources(&source.AnalysisResult{
		Sources: []source.SourceInfo{
			{Type: source.SourceHelm, Name: "my-release", Version: "chart-1.0.0"},
		},
	})
	out := buf.String()
	if !strings.Contains(out, "Helm") {
		t.Errorf("expected Helm in output: %s", out)
	}
	if !strings.Contains(out, "my-release") {
		t.Errorf("expected release name in output: %s", out)
	}
}

func TestRenderFieldTrace(t *testing.T) {
	f, buf := newFormatter()
	ts, _ := time.Parse(time.RFC3339, "2023-10-27T10:00:05Z")
	f.RenderFieldTrace(&managedfields.FieldTrace{
		FieldPath:  "spec.replicas",
		FinalValue: int64(5),
		Owners: []managedfields.FieldOwner{
			{Manager: "kubectl-scale", Operation: "Update", Time: ts},
			{Manager: "helm", Operation: "Update"},
		},
	})
	out := buf.String()
	if !strings.Contains(out, "spec.replicas") {
		t.Errorf("expected field path: %s", out)
	}
	if !strings.Contains(out, "kubectl-scale") {
		t.Errorf("expected manager name: %s", out)
	}
	if !strings.Contains(out, "final owner") {
		t.Errorf("expected final owner note: %s", out)
	}
}

func TestRenderFieldTrace_NoTimestamp(t *testing.T) {
	f, buf := newFormatter()
	f.RenderFieldTrace(&managedfields.FieldTrace{
		FieldPath:  "spec.replicas",
		FinalValue: int64(2),
		Owners: []managedfields.FieldOwner{
			{Manager: "some-controller", Operation: "Apply", HasTimestamp: false},
		},
	})
	out := buf.String()
	if !strings.Contains(out, "sort order may be unreliable") {
		t.Errorf("expected no-timestamp warning in output: %s", out)
	}
}

func TestRenderFieldTrace_WithNote(t *testing.T) {
	f, buf := newFormatter()
	f.RenderFieldTrace(&managedfields.FieldTrace{
		FieldPath: "spec.replicas",
		Note:      "managedFields is empty",
	})
	if !strings.Contains(buf.String(), "managedFields is empty") {
		t.Errorf("expected note in output: %s", buf.String())
	}
}

func TestRenderResourceList_WithNamespace(t *testing.T) {
	f, buf := newFormatter()
	items := []output.ResourceListItem{
		{Namespace: "production", Name: "api-deployment"},
		{Namespace: "staging", Name: "web-service"},
	}
	f.RenderResourceList(items, true)
	out := buf.String()

	// Non-TTY output should have namespace/name format without colors
	if !strings.Contains(out, "production/api-deployment") {
		t.Errorf("expected production/api-deployment in output: %s", out)
	}
	if !strings.Contains(out, "staging/web-service") {
		t.Errorf("expected staging/web-service in output: %s", out)
	}
	// Should not contain ANSI escape codes (buffer is not a TTY)
	if strings.Contains(out, "\033[") {
		t.Errorf("non-TTY output should not contain ANSI codes: %s", out)
	}
}

func TestRenderResourceList_WithoutNamespace(t *testing.T) {
	f, buf := newFormatter()
	items := []output.ResourceListItem{
		{Namespace: "production", Name: "api-deployment"},
		{Namespace: "staging", Name: "web-service"},
	}
	f.RenderResourceList(items, false)
	out := buf.String()

	// When showNamespace is false, should only show names
	if strings.Contains(out, "production/") {
		t.Errorf("expected no namespace prefix when showNamespace=false: %s", out)
	}
	if !strings.Contains(out, "api-deployment") {
		t.Errorf("expected api-deployment in output: %s", out)
	}
	if !strings.Contains(out, "web-service") {
		t.Errorf("expected web-service in output: %s", out)
	}
}

func TestRenderResourceList_ClusterScoped(t *testing.T) {
	f, buf := newFormatter()
	items := []output.ResourceListItem{
		{Namespace: "", Name: "my-node-1"},
		{Namespace: "", Name: "my-node-2"},
	}
	f.RenderResourceList(items, true)
	out := buf.String()

	// Cluster-scoped resources (no namespace) should just show names
	if strings.Contains(out, "/my-node") {
		t.Errorf("cluster-scoped resources should not have namespace prefix: %s", out)
	}
	if !strings.Contains(out, "my-node-1") {
		t.Errorf("expected my-node-1 in output: %s", out)
	}
}

func TestRenderResourceList_Empty(t *testing.T) {
	f, buf := newFormatter()
	f.RenderResourceList([]output.ResourceListItem{}, true)
	if buf.String() != "" {
		t.Errorf("expected empty output for empty list, got: %s", buf.String())
	}
}

func TestRenderBlame_Table(t *testing.T) {
	f, buf := newFormatter()
	ts, _ := time.Parse(time.RFC3339, "2024-01-15T14:22:05Z")
	blames := []managedfields.FieldBlame{
		{
			FieldPath: "spec.replicas",
			Owner:     managedfields.FieldOwner{Manager: "kubectl-scale", Operation: "Update", Time: ts},
			HasOwner:  true,
		},
		{
			FieldPath: "spec.selector.matchLabels.app",
			Owner:     managedfields.FieldOwner{Manager: "helm", Operation: "Apply"},
			HasOwner:  true,
		},
		{
			FieldPath: "spec.unknown",
			HasOwner:  false,
		},
	}
	f.RenderBlame(blames, nil, output.ResourceMeta{}, "", "table")
	out := buf.String()

	if !strings.Contains(out, "Field Blame") {
		t.Errorf("expected header: %s", out)
	}
	if !strings.Contains(out, "FIELD") || !strings.Contains(out, "MANAGER") {
		t.Errorf("expected column headers: %s", out)
	}
	if !strings.Contains(out, "Age:") {
		t.Errorf("expected Age: line before table: %s", out)
	}
	if !strings.Contains(out, "spec.replicas") {
		t.Errorf("expected spec.replicas: %s", out)
	}
	if !strings.Contains(out, "kubectl-scale") {
		t.Errorf("expected kubectl-scale: %s", out)
	}
	if !strings.Contains(out, "2024-01-15T14:22:05Z") {
		t.Errorf("expected timestamp: %s", out)
	}
	if !strings.Contains(out, "(unowned)") {
		t.Errorf("expected (unowned) for field with no owner: %s", out)
	}
	// Non-TTY
	if strings.Contains(out, "\033[") {
		t.Errorf("non-TTY output should not contain ANSI codes: %s", out)
	}
	// Zero CreationTimestamp => "Age: unknown"
	if !strings.Contains(out, "Age: unknown") {
		t.Errorf("expected 'Age: unknown' in output: %s", out)
	}
}

func TestRenderBlame_Table_NoTimestamp(t *testing.T) {
	f, buf := newFormatter()
	blames := []managedfields.FieldBlame{
		{
			FieldPath: "spec.replicas",
			Owner:     managedfields.FieldOwner{Manager: "some-controller", Operation: "Apply", HasTimestamp: false},
			HasOwner:  true,
		},
	}
	f.RenderBlame(blames, nil, output.ResourceMeta{}, "", "table")
	out := buf.String()
	if !strings.Contains(out, "(no timestamp)") {
		t.Errorf("expected (no timestamp) in blame table output: %s", out)
	}
}

func TestRenderBlame_Table_Note(t *testing.T) {
	f, buf := newFormatter()
	f.RenderBlame(nil, nil, output.ResourceMeta{}, "managedFields is empty", "table")
	out := buf.String()
	if !strings.Contains(out, "managedFields is empty") {
		t.Errorf("expected note in output: %s", out)
	}
}

func TestRenderBlame_Annotated(t *testing.T) {
	f, buf := newFormatter()
	ts, _ := time.Parse(time.RFC3339, "2024-01-15T14:22:05Z")
	blames := []managedfields.FieldBlame{
		{
			FieldPath: "spec.replicas",
			Owner:     managedfields.FieldOwner{Manager: "kubectl-scale", Operation: "Update", Time: ts},
			HasOwner:  true,
		},
		{
			FieldPath: "spec.selector.matchLabels.app",
			Owner:     managedfields.FieldOwner{Manager: "helm", Operation: "Apply"},
			HasOwner:  true,
		},
	}
	objData := map[string]interface{}{
		"spec": map[string]interface{}{
			"replicas": int64(5),
			"selector": map[string]interface{}{
				"matchLabels": map[string]interface{}{
					"app": "api",
				},
			},
		},
	}
	f.RenderBlame(blames, objData, output.ResourceMeta{}, "", "annotated")
	out := buf.String()

	if !strings.Contains(out, "Field Blame (annotated)") {
		t.Errorf("expected annotated header: %s", out)
	}
	if !strings.Contains(out, "kubectl-scale") {
		t.Errorf("expected kubectl-scale annotation: %s", out)
	}
	if !strings.Contains(out, "helm") {
		t.Errorf("expected helm annotation: %s", out)
	}
	if !strings.Contains(out, "replicas: 5") {
		t.Errorf("expected replicas leaf value: %s", out)
	}
	if !strings.Contains(out, "app: api") {
		t.Errorf("expected app leaf value: %s", out)
	}
	// Non-TTY
	if strings.Contains(out, "\033[") {
		t.Errorf("non-TTY output should not contain ANSI codes: %s", out)
	}
}

func TestRenderBlame_Annotated_Note(t *testing.T) {
	f, buf := newFormatter()
	f.RenderBlame(nil, nil, output.ResourceMeta{}, "managedFields is empty", "annotated")
	out := buf.String()
	if !strings.Contains(out, "managedFields is empty") {
		t.Errorf("expected note in annotated output: %s", out)
	}
}

func TestRenderBlame_Table_Quiet(t *testing.T) {
	buf := &bytes.Buffer{}
	f := output.NewTextFormatter(buf)
	f.SetQuiet(true)
	blames := []managedfields.FieldBlame{
		{FieldPath: "spec.replicas", Owner: managedfields.FieldOwner{Manager: "helm", Operation: "Apply"}, HasOwner: true},
	}
	f.RenderBlame(blames, nil, output.ResourceMeta{}, "", "table")
	out := buf.String()
	if strings.Contains(out, "Field Blame") {
		t.Errorf("quiet mode should suppress header, got: %s", out)
	}
	if !strings.Contains(out, "spec.replicas") {
		t.Errorf("expected blame content in quiet mode: %s", out)
	}
}

func TestRenderBlame_Annotated_Quiet(t *testing.T) {
	buf := &bytes.Buffer{}
	f := output.NewTextFormatter(buf)
	f.SetQuiet(true)
	objData := map[string]interface{}{"spec": map[string]interface{}{"replicas": int64(3)}}
	blames := []managedfields.FieldBlame{
		{FieldPath: "spec.replicas", Owner: managedfields.FieldOwner{Manager: "helm", Operation: "Apply"}, HasOwner: true},
	}
	f.RenderBlame(blames, objData, output.ResourceMeta{}, "", "annotated")
	out := buf.String()
	if strings.Contains(out, "Field Blame") {
		t.Errorf("quiet mode should suppress header, got: %s", out)
	}
}
