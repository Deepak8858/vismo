package source_test

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/Veinar/vismo/internal/source"
)

func makeObj(labels, annotations map[string]string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetLabels(labels)
	obj.SetAnnotations(annotations)
	return obj
}

func TestDetectHelm(t *testing.T) {
	tests := []struct {
		name        string
		labels      map[string]string
		annotations map[string]string
		wantNil     bool
		wantName    string
		wantVersion string
	}{
		{
			name:        "helm managed",
			labels:      map[string]string{"app.kubernetes.io/managed-by": "Helm"},
			annotations: map[string]string{"meta.helm.sh/release-name": "my-app", "helm.sh/chart": "my-app-1.2.3"},
			wantNil:     false,
			wantName:    "my-app",
			wantVersion: "my-app-1.2.3",
		},
		{
			name:    "not helm managed",
			labels:  map[string]string{"app.kubernetes.io/managed-by": "kustomize"},
			wantNil: true,
		},
		{
			name:    "no labels",
			labels:  map[string]string{},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := makeObj(tt.labels, tt.annotations)
			si := source.DetectHelm(obj)
			if tt.wantNil {
				if si != nil {
					t.Errorf("expected nil, got %+v", si)
				}
				return
			}
			if si == nil {
				t.Fatal("expected SourceInfo, got nil")
			}
			if si.Type != source.SourceHelm {
				t.Errorf("type = %q, want %q", si.Type, source.SourceHelm)
			}
			if si.Name != tt.wantName {
				t.Errorf("name = %q, want %q", si.Name, tt.wantName)
			}
			if si.Version != tt.wantVersion {
				t.Errorf("version = %q, want %q", si.Version, tt.wantVersion)
			}
		})
	}
}

func TestDetectArgoCD(t *testing.T) {
	tests := []struct {
		name        string
		labels      map[string]string
		annotations map[string]string
		wantNil     bool
		wantName    string
	}{
		{
			name:     "argocd label",
			labels:   map[string]string{"argocd.argoproj.io/app-name": "my-argocd-app"},
			wantNil:  false,
			wantName: "my-argocd-app",
		},
		{
			name:        "argocd tracking annotation only",
			labels:      map[string]string{},
			annotations: map[string]string{"argocd.argoproj.io/tracking-id": "my-app:apps/Deployment:ns/name"},
			wantNil:     false,
		},
		{
			name:    "not argocd",
			labels:  map[string]string{"app": "my-app"},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := makeObj(tt.labels, tt.annotations)
			si := source.DetectArgoCD(obj)
			if tt.wantNil {
				if si != nil {
					t.Errorf("expected nil, got %+v", si)
				}
				return
			}
			if si == nil {
				t.Fatal("expected SourceInfo, got nil")
			}
			if si.Type != source.SourceArgoCD {
				t.Errorf("type = %q, want %q", si.Type, source.SourceArgoCD)
			}
			if tt.wantName != "" && si.Name != tt.wantName {
				t.Errorf("name = %q, want %q", si.Name, tt.wantName)
			}
		})
	}
}

func TestDetectFlux(t *testing.T) {
	tests := []struct {
		name    string
		labels  map[string]string
		wantNil bool
	}{
		{
			name:    "flux kustomize",
			labels:  map[string]string{"kustomize.toolkit.fluxcd.io/name": "infra"},
			wantNil: false,
		},
		{
			name:    "flux helm",
			labels:  map[string]string{"helm.toolkit.fluxcd.io/name": "prometheus"},
			wantNil: false,
		},
		{
			name:    "not flux",
			labels:  map[string]string{"app": "foo"},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := makeObj(tt.labels, nil)
			si := source.DetectFlux(obj)
			if tt.wantNil && si != nil {
				t.Errorf("expected nil, got %+v", si)
			}
			if !tt.wantNil && si == nil {
				t.Error("expected SourceInfo, got nil")
			}
		})
	}
}

func TestDetectKubectl(t *testing.T) {
	t.Run("with last-applied", func(t *testing.T) {
		obj := makeObj(nil, map[string]string{
			"kubectl.kubernetes.io/last-applied-configuration": `{"apiVersion":"apps/v1"}`,
		})
		si := source.DetectKubectl(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
		if si.Type != source.SourceKubectl {
			t.Errorf("type = %q, want %q", si.Type, source.SourceKubectl)
		}
	})

	t.Run("without annotation", func(t *testing.T) {
		obj := makeObj(nil, nil)
		if si := source.DetectKubectl(obj); si != nil {
			t.Errorf("expected nil, got %+v", si)
		}
	})
}

func TestAnalyze(t *testing.T) {
	obj := makeObj(
		map[string]string{
			"app.kubernetes.io/managed-by": "Helm",
			"argocd.argoproj.io/app-name":  "my-app",
		},
		map[string]string{
			"meta.helm.sh/release-name": "my-app",
			"helm.sh/chart":             "my-app-1.0.0",
		},
	)
	result := source.Analyze(obj)
	if len(result.Sources) != 2 {
		t.Errorf("expected 2 sources, got %d: %+v", len(result.Sources), result.Sources)
	}
}

func TestDetectCrossplane(t *testing.T) {
	t.Run("crossplane label", func(t *testing.T) {
		obj := makeObj(map[string]string{"crossplane.io/composite": "my-composite"}, nil)
		si := source.DetectCrossplane(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
		if si.Type != source.SourceCrossplane {
			t.Errorf("type = %q, want %q", si.Type, source.SourceCrossplane)
		}
	})
	t.Run("composition annotation", func(t *testing.T) {
		obj := makeObj(nil, map[string]string{"crossplane.io/composition-resource-name": "my-resource"})
		si := source.DetectCrossplane(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
	})
	t.Run("not crossplane", func(t *testing.T) {
		obj := makeObj(map[string]string{"app": "foo"}, nil)
		if si := source.DetectCrossplane(obj); si != nil {
			t.Errorf("expected nil, got %+v", si)
		}
	})
}

func TestDetectArgoRollouts(t *testing.T) {
	t.Run("managed-by label", func(t *testing.T) {
		obj := makeObj(map[string]string{"app.kubernetes.io/managed-by": "argo-rollouts"}, nil)
		si := source.DetectArgoRollouts(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
		if si.Type != source.SourceArgoRollouts {
			t.Errorf("type = %q, want %q", si.Type, source.SourceArgoRollouts)
		}
	})
	t.Run("not argo rollouts", func(t *testing.T) {
		obj := makeObj(map[string]string{"app": "foo"}, nil)
		if si := source.DetectArgoRollouts(obj); si != nil {
			t.Errorf("expected nil, got %+v", si)
		}
	})
}

func TestDetectKarpenter(t *testing.T) {
	t.Run("karpenter label", func(t *testing.T) {
		obj := makeObj(map[string]string{"karpenter.sh/nodepool": "default"}, nil)
		si := source.DetectKarpenter(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
		if si.Type != source.SourceKarpenter {
			t.Errorf("type = %q, want %q", si.Type, source.SourceKarpenter)
		}
	})
	t.Run("not karpenter", func(t *testing.T) {
		obj := makeObj(map[string]string{"app": "foo"}, nil)
		if si := source.DetectKarpenter(obj); si != nil {
			t.Errorf("expected nil, got %+v", si)
		}
	})
}

func TestDetectCAPI(t *testing.T) {
	t.Run("capi label", func(t *testing.T) {
		obj := makeObj(map[string]string{"cluster.x-k8s.io/cluster-name": "my-cluster"}, nil)
		si := source.DetectCAPI(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
		if si.Type != source.SourceCAPI {
			t.Errorf("type = %q, want %q", si.Type, source.SourceCAPI)
		}
	})
	t.Run("not capi", func(t *testing.T) {
		obj := makeObj(map[string]string{"app": "foo"}, nil)
		if si := source.DetectCAPI(obj); si != nil {
			t.Errorf("expected nil, got %+v", si)
		}
	})
}

func TestDetectOLM(t *testing.T) {
	t.Run("olm label", func(t *testing.T) {
		obj := makeObj(map[string]string{"operators.coreos.com/my-operator.my-ns": ""}, nil)
		si := source.DetectOLM(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
		if si.Type != source.SourceOLM {
			t.Errorf("type = %q, want %q", si.Type, source.SourceOLM)
		}
	})
	t.Run("olm annotation", func(t *testing.T) {
		obj := makeObj(nil, map[string]string{"olm.operatorgroup": "my-og"})
		si := source.DetectOLM(obj)
		if si == nil {
			t.Fatal("expected SourceInfo, got nil")
		}
	})
	t.Run("not olm", func(t *testing.T) {
		obj := makeObj(map[string]string{"app": "foo"}, nil)
		if si := source.DetectOLM(obj); si != nil {
			t.Errorf("expected nil, got %+v", si)
		}
	})
}
