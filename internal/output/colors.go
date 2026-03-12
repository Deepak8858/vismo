package output

import (
	"hash/fnv"
	"os"
	"strings"
)

var noColor bool

func init() {
	if os.Getenv("NO_COLOR") != "" {
		noColor = true
	}
}

// SetNoColor sets whether ANSI colors should be disabled.
func SetNoColor(disable bool) {
	noColor = disable
}

// IsColorDisabled returns true if ANSI colors are disabled.
func IsColorDisabled() bool {
	return noColor
}

// Namespace color palette using ANSI 256-color codes.
// These colors are chosen for good visibility on both light and dark terminals.
var namespaceColors = []string{
	"\033[38;5;39m",  // Deep sky blue
	"\033[38;5;208m", // Orange
	"\033[38;5;170m", // Orchid/pink
	"\033[38;5;34m",  // Green
	"\033[38;5;220m", // Gold
	"\033[38;5;99m",  // Medium purple
	"\033[38;5;37m",  // Teal
	"\033[38;5;203m", // Indian red
}

// ColorReset returns the ANSI escape code to reset text formatting, or empty if colors are disabled.
func ColorReset() string {
	if noColor {
		return ""
	}
	return "\033[0m"
}

// Manager colour palette for the blame table.
const (
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
)

// ColorForManager returns an ANSI colour code for a manager name.
// helm → cyan, argocd/flux → green, kustomize → yellow, kubectl-* → red.
func ColorForManager(manager string) string {
	if noColor {
		return ""
	}
	lower := strings.ToLower(manager)
	switch {
	case strings.Contains(lower, "helm"):
		return colorCyan
	case strings.Contains(lower, "argocd") || strings.Contains(lower, "flux"):
		return colorGreen
	case strings.Contains(lower, "kustomize"):
		return colorYellow
	case strings.HasPrefix(lower, "kubectl"):
		return colorRed
	default:
		return ""
	}
}

// ColorForNamespace returns a deterministic ANSI color code for a namespace.
// The same namespace always maps to the same color using FNV-1a hashing.
func ColorForNamespace(namespace string) string {
	if noColor {
		return ""
	}
	h := fnv.New32a()
	h.Write([]byte(namespace))
	idx := h.Sum32() % uint32(len(namespaceColors))
	return namespaceColors[idx]
}
