package managedfields_test

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/Veinar/vismo/internal/managedfields"
)

func TestBlameResource_SingleManager(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]interface{}{}}
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{
		{
			Manager:    "helm",
			Operation:  metav1.ManagedFieldsOperationApply,
			APIVersion: "apps/v1",
			Time:       makeTime("2024-01-08T10:00:00Z"),
			FieldsV1: fieldsV1(t, map[string]interface{}{
				"f:spec": map[string]interface{}{
					"f:replicas": map[string]interface{}{},
					"f:selector": map[string]interface{}{
						"f:matchLabels": map[string]interface{}{
							"f:app": map[string]interface{}{},
						},
					},
				},
			}),
		},
	})

	blames, err := managedfields.BlameResource(obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(blames) == 0 {
		t.Fatal("expected non-empty blame list")
	}

	byPath := make(map[string]managedfields.FieldBlame)
	for _, b := range blames {
		byPath[b.FieldPath] = b
	}

	for _, path := range []string{"spec.replicas", "spec.selector.matchLabels.app"} {
		b, ok := byPath[path]
		if !ok {
			t.Errorf("path %q not found in blame output", path)
			continue
		}
		if !b.HasOwner {
			t.Errorf("path %q: expected HasOwner=true", path)
		}
		if b.Owner.Manager != "helm" {
			t.Errorf("path %q: manager = %q, want %q", path, b.Owner.Manager, "helm")
		}
	}

	// Verify output is sorted by path
	for i := 1; i < len(blames); i++ {
		if blames[i].FieldPath < blames[i-1].FieldPath {
			t.Errorf("blame output not sorted: %q after %q", blames[i].FieldPath, blames[i-1].FieldPath)
		}
	}
}

func TestBlameResource_MultipleManagers_NewestWins(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]interface{}{}}

	replicasField := map[string]interface{}{
		"f:spec": map[string]interface{}{
			"f:replicas": map[string]interface{}{},
		},
	}

	obj.SetManagedFields([]metav1.ManagedFieldsEntry{
		{
			Manager:   "helm",
			Operation: metav1.ManagedFieldsOperationApply,
			Time:      makeTime("2024-01-08T10:00:00Z"),
			FieldsV1:  fieldsV1(t, replicasField),
		},
		{
			Manager:   "kubectl-scale",
			Operation: metav1.ManagedFieldsOperationUpdate,
			Time:      makeTime("2024-01-15T14:22:05Z"),
			FieldsV1:  fieldsV1(t, replicasField),
		},
	})

	blames, err := managedfields.BlameResource(obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(blames) != 1 {
		t.Fatalf("expected 1 blame entry, got %d", len(blames))
	}
	b := blames[0]
	if b.FieldPath != "spec.replicas" {
		t.Errorf("path = %q, want spec.replicas", b.FieldPath)
	}
	if !b.HasOwner {
		t.Error("expected HasOwner=true")
	}
	// Newest manager should win
	if b.Owner.Manager != "kubectl-scale" {
		t.Errorf("owner = %q, want kubectl-scale", b.Owner.Manager)
	}
}

func TestBlameResource_EmptyManagedFields(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]interface{}{}}

	blames, err := managedfields.BlameResource(obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blames != nil {
		t.Errorf("expected nil blames for empty managedFields, got %v", blames)
	}
}

func TestBlameResource_ArrayItems_BracketNotation(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]interface{}{}}
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{
		{
			Manager:   "helm",
			Operation: metav1.ManagedFieldsOperationApply,
			Time:      makeTime("2024-01-08T10:00:00Z"),
			FieldsV1: fieldsV1(t, map[string]interface{}{
				"f:spec": map[string]interface{}{
					"f:containers": map[string]interface{}{
						`k:{"name":"api"}`: map[string]interface{}{
							"f:image": map[string]interface{}{},
						},
					},
				},
			}),
		},
	})

	blames, err := managedfields.BlameResource(obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byPath := make(map[string]managedfields.FieldBlame)
	for _, b := range blames {
		byPath[b.FieldPath] = b
	}

	// Should have a path with bracket notation for the array item
	found := false
	for path, b := range byPath {
		if path == "spec.containers[name=api].image" {
			found = true
			if !b.HasOwner || b.Owner.Manager != "helm" {
				t.Errorf("path %q: expected helm owner, got %+v", path, b.Owner)
			}
		}
	}
	if !found {
		t.Errorf("expected path spec.containers[name=api].image in blame output, got: %v", byPath)
	}
}
