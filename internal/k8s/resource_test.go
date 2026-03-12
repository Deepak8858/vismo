package k8s_test

import (
	"testing"

	"github.com/Veinar/vismo/internal/k8s"
)

func TestParseResourceArg(t *testing.T) {
	tests := []struct {
		input    string
		wantType string
		wantName string
	}{
		{"deploy/api", "deploy", "api"},
		{"deployment/api-server", "deployment", "api-server"},
		{"pods", "pods", ""},
		{"deploy/", "deploy", ""},
		{"/name", "", "name"},
		{"ns/my-namespace", "ns", "my-namespace"},
		{"configmap/my-config", "configmap", "my-config"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			gotType, gotName := k8s.ParseResourceArg(tt.input)
			if gotType != tt.wantType {
				t.Errorf("ParseResourceArg(%q) type = %q, want %q", tt.input, gotType, tt.wantType)
			}
			if gotName != tt.wantName {
				t.Errorf("ParseResourceArg(%q) name = %q, want %q", tt.input, gotName, tt.wantName)
			}
		})
	}
}
