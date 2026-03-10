package k8s_test

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/Veinar/vismo/internal/k8s"
)

func TestListAccessibleNamespaces_Success(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "default"}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system"}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "production"}},
	)

	client := k8s.NewClientWithClientset(clientset)
	namespaces, err := client.ListAccessibleNamespaces(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(namespaces) != 3 {
		t.Errorf("expected 3 namespaces, got %d", len(namespaces))
	}

	expected := map[string]bool{"default": true, "kube-system": true, "production": true}
	for _, ns := range namespaces {
		if !expected[ns] {
			t.Errorf("unexpected namespace: %s", ns)
		}
	}
}

func TestListAccessibleNamespaces_Forbidden(t *testing.T) {
	clientset := fake.NewSimpleClientset()
	clientset.PrependReactor("list", "namespaces", func(action k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.NewForbidden(
			schema.GroupResource{Group: "", Resource: "namespaces"},
			"",
			nil,
		)
	})

	client := k8s.NewClientWithClientset(clientset)
	namespaces, err := client.ListAccessibleNamespaces(context.Background())
	if err != nil {
		t.Fatalf("expected nil error on forbidden, got: %v", err)
	}
	if namespaces != nil {
		t.Errorf("expected nil namespaces on forbidden, got: %v", namespaces)
	}
}

func TestListAccessibleNamespaces_Empty(t *testing.T) {
	clientset := fake.NewSimpleClientset()

	client := k8s.NewClientWithClientset(clientset)
	namespaces, err := client.ListAccessibleNamespaces(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(namespaces) != 0 {
		t.Errorf("expected empty namespaces, got %d", len(namespaces))
	}
}
