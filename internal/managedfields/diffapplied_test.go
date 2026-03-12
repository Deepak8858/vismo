package managedfields_test

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/Veinar/vismo/internal/managedfields"
)

func TestDiffApplied_NoAnnotation(t *testing.T) {
	obj := &unstructured.Unstructured{}
	obj.SetName("test")
	result, err := managedfields.DiffApplied(obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil result when annotation absent, got %+v", result)
	}
}

func TestDiffApplied_WithAnnotation_NoChanges(t *testing.T) {
	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"metadata": map[string]interface{}{
				"name": "api",
				"annotations": map[string]interface{}{
					"kubectl.kubernetes.io/last-applied-configuration": `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"api"}}`,
				},
			},
		},
	}
	result, err := managedfields.DiffApplied(obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result, got nil")
	}
	if len(result.Changed) != 0 {
		t.Errorf("expected no changed fields, got %d: %+v", len(result.Changed), result.Changed)
	}
}

func TestDiffApplied_WithChanges(t *testing.T) {
	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"metadata": map[string]interface{}{
				"name": "api",
				"annotations": map[string]interface{}{
					"kubectl.kubernetes.io/last-applied-configuration": `{"apiVersion":"apps/v1","spec":{"replicas":1}}`,
				},
			},
			"spec": map[string]interface{}{
				"replicas": float64(3),
			},
		},
	}
	result, err := managedfields.DiffApplied(obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result, got nil")
	}
	// spec.replicas differs (3 vs 1)
	if len(result.Changed) == 0 {
		t.Error("expected at least one changed field")
	}
	foundReplicas := false
	for _, c := range result.Changed {
		if c.FieldPath == "spec.replicas" {
			foundReplicas = true
		}
	}
	if !foundReplicas {
		t.Errorf("expected spec.replicas in changed fields, got: %+v", result.Changed)
	}
}
