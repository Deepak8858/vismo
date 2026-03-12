package managedfields_test

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/Veinar/vismo/internal/managedfields"
)

func TestWalkOwnerChain(t *testing.T) {
	t.Run("with owner references", func(t *testing.T) {
		obj := &unstructured.Unstructured{}
		obj.SetOwnerReferences([]metav1.OwnerReference{
			{
				APIVersion: "apps/v1",
				Kind:       "ReplicaSet",
				Name:       "api-rs-abc",
				UID:        "uid-123",
			},
			{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
				Name:       "api",
				UID:        "uid-456",
			},
		})

		chain := managedfields.WalkOwnerChain(obj)
		if len(chain) != 2 {
			t.Fatalf("expected 2 entries, got %d", len(chain))
		}
		if chain[0].Kind != "ReplicaSet" {
			t.Errorf("expected Kind ReplicaSet, got %q", chain[0].Kind)
		}
		if chain[0].Name != "api-rs-abc" {
			t.Errorf("expected Name api-rs-abc, got %q", chain[0].Name)
		}
		if chain[0].APIVersion != "apps/v1" {
			t.Errorf("expected APIVersion apps/v1, got %q", chain[0].APIVersion)
		}
		if chain[1].Kind != "Deployment" {
			t.Errorf("expected Kind Deployment, got %q", chain[1].Kind)
		}
	})

	t.Run("no owner references", func(t *testing.T) {
		obj := &unstructured.Unstructured{}
		chain := managedfields.WalkOwnerChain(obj)
		if chain != nil {
			t.Errorf("expected nil chain for object without ownerReferences, got %v", chain)
		}
	})
}
