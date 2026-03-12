package output_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/Veinar/vismo/internal/managedfields"
	"github.com/Veinar/vismo/internal/output"
	"github.com/Veinar/vismo/internal/source"
)

func newJSONFormatter() (*output.JSONFormatter, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return output.NewJSONFormatter(buf), buf
}

func TestJSONFormatter_RenderResource(t *testing.T) {
	f, buf := newJSONFormatter()
	f.RenderResource([]byte("apiVersion: apps/v1\nkind: Deployment\n"))
	f.Flush()

	var out map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON: %v\noutput: %s", err, buf.String())
	}
	res, ok := out["resource"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected resource object, got: %T", out["resource"])
	}
	if res["apiVersion"] != "apps/v1" {
		t.Errorf("expected apiVersion apps/v1, got %v", res["apiVersion"])
	}
}

func TestJSONFormatter_RenderSources(t *testing.T) {
	f, buf := newJSONFormatter()
	f.RenderSources(&source.AnalysisResult{
		Sources: []source.SourceInfo{
			{Type: source.SourceHelm, Name: "my-release", Version: "1.0.0"},
		},
	})
	f.Flush()

	var out map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	srcs, ok := out["sources"].([]interface{})
	if !ok || len(srcs) != 1 {
		t.Fatalf("expected 1 source, got: %v", out["sources"])
	}
	s := srcs[0].(map[string]interface{})
	if s["type"] != "Helm" {
		t.Errorf("expected type Helm, got %v", s["type"])
	}
	if s["name"] != "my-release" {
		t.Errorf("expected name my-release, got %v", s["name"])
	}
}

func TestJSONFormatter_RenderFieldTrace(t *testing.T) {
	ts := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	f, buf := newJSONFormatter()
	f.RenderFieldTrace(&managedfields.FieldTrace{
		FieldPath:  "spec.replicas",
		FinalValue: float64(3),
		Owners: []managedfields.FieldOwner{
			{Manager: "helm", Operation: "Apply", Time: ts, HasTimestamp: true, APIVersion: "apps/v1"},
		},
	})
	f.Flush()

	var out map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	ft, ok := out["fieldTrace"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected fieldTrace object, got: %T", out["fieldTrace"])
	}
	if ft["fieldPath"] != "spec.replicas" {
		t.Errorf("expected fieldPath spec.replicas, got %v", ft["fieldPath"])
	}
	owners, ok := ft["owners"].([]interface{})
	if !ok || len(owners) != 1 {
		t.Fatalf("expected 1 owner, got: %v", ft["owners"])
	}
	owner := owners[0].(map[string]interface{})
	if owner["manager"] != "helm" {
		t.Errorf("expected manager helm, got %v", owner["manager"])
	}
	if owner["hasTimestamp"] != true {
		t.Errorf("expected hasTimestamp true, got %v", owner["hasTimestamp"])
	}
}

func TestJSONFormatter_RenderResourceList(t *testing.T) {
	f, buf := newJSONFormatter()
	f.RenderResourceList([]output.ResourceListItem{
		{Namespace: "default", Name: "api"},
		{Namespace: "staging", Name: "worker"},
	}, true)
	f.Flush()

	var out map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	items, ok := out["items"].([]interface{})
	if !ok || len(items) != 2 {
		t.Fatalf("expected 2 items, got: %v", out["items"])
	}
}

func TestJSONFormatter_RenderBlame(t *testing.T) {
	ts := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	f, buf := newJSONFormatter()
	f.RenderBlame([]managedfields.FieldBlame{
		{
			FieldPath: "spec.replicas",
			Owner:     managedfields.FieldOwner{Manager: "helm", Operation: "Apply", Time: ts, HasTimestamp: true},
			HasOwner:  true,
		},
		{FieldPath: "metadata.name", HasOwner: false},
	}, nil, output.ResourceMeta{}, "", "table")
	f.Flush()

	var out map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON: %v\noutput: %s", err, buf.String())
	}
	blame, ok := out["blame"].([]interface{})
	if !ok || len(blame) != 2 {
		t.Fatalf("expected 2 blame entries, got: %v", out["blame"])
	}
	first := blame[0].(map[string]interface{})
	if first["fieldPath"] != "spec.replicas" {
		t.Errorf("unexpected fieldPath: %v", first["fieldPath"])
	}
	if first["hasOwner"] != true {
		t.Errorf("expected hasOwner true, got %v", first["hasOwner"])
	}
	second := blame[1].(map[string]interface{})
	if second["hasOwner"] != false {
		t.Errorf("expected hasOwner false for unowned field")
	}
	if _, exists := second["owner"]; exists {
		t.Errorf("unowned entry should not have owner field")
	}
}

func TestJSONFormatter_NoTimestampOwner(t *testing.T) {
	f, buf := newJSONFormatter()
	f.RenderFieldTrace(&managedfields.FieldTrace{
		FieldPath:  "spec.replicas",
		FinalValue: 1,
		Owners: []managedfields.FieldOwner{
			{Manager: "kubectl", Operation: "Update", HasTimestamp: false},
		},
	})
	f.Flush()

	var out map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	ft := out["fieldTrace"].(map[string]interface{})
	owners := ft["owners"].([]interface{})
	owner := owners[0].(map[string]interface{})
	if _, exists := owner["time"]; exists {
		t.Errorf("owner with no timestamp should omit time field")
	}
	if owner["hasTimestamp"] != false {
		t.Errorf("expected hasTimestamp false")
	}
}
