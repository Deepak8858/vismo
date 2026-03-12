package output_test

import (
	"testing"

	"github.com/Veinar/vismo/internal/output"
)

func TestColorForNamespace_Deterministic(t *testing.T) {
	// Same namespace should always return the same color
	namespaces := []string{"default", "kube-system", "production", "staging", "development"}

	for _, ns := range namespaces {
		color1 := output.ColorForNamespace(ns)
		color2 := output.ColorForNamespace(ns)
		if color1 != color2 {
			t.Errorf("ColorForNamespace(%q) not deterministic: got %q and %q", ns, color1, color2)
		}
	}
}

func TestColorForNamespace_Distribution(t *testing.T) {
	// Test that different namespaces get distributed across colors
	namespaces := []string{
		"default", "kube-system", "kube-public", "kube-node-lease",
		"production", "staging", "development", "testing",
		"monitoring", "logging", "ingress-nginx", "cert-manager",
		"argocd", "flux-system", "istio-system", "linkerd",
	}

	colorCounts := make(map[string]int)
	for _, ns := range namespaces {
		color := output.ColorForNamespace(ns)
		colorCounts[color]++
	}

	// With 16 namespaces and 8 colors, we should see multiple colors used
	if len(colorCounts) < 4 {
		t.Errorf("poor color distribution: only %d colors used for %d namespaces", len(colorCounts), len(namespaces))
	}
}

func TestColorForNamespace_ReturnsValidANSI(t *testing.T) {
	namespaces := []string{"default", "production", "test-namespace-with-long-name"}

	for _, ns := range namespaces {
		color := output.ColorForNamespace(ns)
		// All colors should start with ANSI escape sequence
		if len(color) < 4 || color[:2] != "\033[" {
			t.Errorf("ColorForNamespace(%q) returned invalid ANSI code: %q", ns, color)
		}
	}
}

func TestColorReset(t *testing.T) {
	output.SetNoColor(false)
	expected := "\033[0m"
	if output.ColorReset() != expected {
		t.Errorf("ColorReset() = %q, want %q", output.ColorReset(), expected)
	}

	output.SetNoColor(true)
	if output.ColorReset() != "" {
		t.Errorf("ColorReset() with no-color = %q, want %q", output.ColorReset(), "")
	}
	output.SetNoColor(false) // reset for other tests
}

func TestNoColor(t *testing.T) {
	output.SetNoColor(true)
	defer output.SetNoColor(false)

	if output.ColorForNamespace("default") != "" {
		t.Errorf("ColorForNamespace should return empty string when no-color is set")
	}

	if output.ColorForManager("helm") != "" {
		t.Errorf("ColorForManager should return empty string when no-color is set")
	}
}
