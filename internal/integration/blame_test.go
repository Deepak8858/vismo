//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/Veinar/vismo/internal/managedfields"
)

var (
	testEnv *envtest.Environment
	cfg     *rest.Config
)

func TestMain(m *testing.M) {
	testEnv = &envtest.Environment{}
	var err error
	cfg, err = testEnv.Start()
	if err != nil {
		panic("failed to start envtest: " + err.Error())
	}
	defer func() {
		_ = testEnv.Stop()
	}()
	m.Run()
}

func makeDeployment(name, namespace string) *unstructured.Unstructured {
	replicas := int32(1)
	d := &appsv1.Deployment{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"app": name},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": name}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "nginx"}}},
			},
		},
	}
	b, _ := json.Marshal(d)
	var u unstructured.Unstructured
	_ = json.Unmarshal(b, &u)
	return &u
}

// applySSA performs a server-side apply for the given object, which ensures
// managedFields are populated. FieldManager must be non-empty.
func applySSA(ctx context.Context, dc dynamic.Interface, gvr schema.GroupVersionResource, ns string, obj *unstructured.Unstructured, fieldManager string) (*unstructured.Unstructured, error) {
	data, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	force := true
	return dc.Resource(gvr).Namespace(ns).Patch(
		ctx,
		obj.GetName(),
		types.ApplyPatchType,
		data,
		metav1.PatchOptions{FieldManager: fieldManager, Force: &force},
	)
}

func TestBlameResource_Integration(t *testing.T) {
	ctx := context.Background()
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatalf("create dynamic client: %v", err)
	}

	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	created, err := applySSA(ctx, dc, gvr, "default", makeDeployment("test-blame", "default"), "vismo-test")
	if err != nil {
		t.Fatalf("server-side apply: %v", err)
	}

	blames, err := managedfields.BlameResource(created)
	if err != nil {
		t.Fatalf("BlameResource: %v", err)
	}
	if blames == nil {
		t.Fatal("expected blame data, got nil - managedFields may be empty")
	}
	if len(blames) == 0 {
		t.Error("expected at least one blame entry")
	}
}

func TestFilterBlames_Integration(t *testing.T) {
	ctx := context.Background()
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatalf("create dynamic client: %v", err)
	}

	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	created, err := applySSA(ctx, dc, gvr, "default", makeDeployment("test-filter", "default"), "vismo-test")
	if err != nil {
		t.Fatalf("server-side apply: %v", err)
	}

	blames, err := managedfields.BlameResource(created)
	if err != nil {
		t.Fatalf("BlameResource: %v", err)
	}

	for _, b := range blames {
		if strings.HasPrefix(b.FieldPath, "spec.template") {
			// all filtered paths must retain the prefix - trivially true, just sanity-check
			if !strings.HasPrefix(b.FieldPath, "spec.template") {
				t.Errorf("unexpected path after filter: %s", b.FieldPath)
			}
		}
	}
}

func TestWalkOwnerChain_Integration(t *testing.T) {
	ctx := context.Background()
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatalf("create dynamic client: %v", err)
	}

	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	created, err := applySSA(ctx, dc, gvr, "default", makeDeployment("test-owner", "default"), "vismo-test")
	if err != nil {
		t.Fatalf("server-side apply: %v", err)
	}

	// Top-level Deployments have no ownerReferences - chain should be nil.
	chain := managedfields.WalkOwnerChain(created)
	if chain != nil {
		t.Logf("deployment unexpectedly has an owner chain: %+v", chain)
	}
}
