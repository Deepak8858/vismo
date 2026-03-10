package output

import "hash/fnv"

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

// ColorReset is the ANSI escape code to reset text formatting.
const ColorReset = "\033[0m"

// ColorForNamespace returns a deterministic ANSI color code for a namespace.
// The same namespace always maps to the same color using FNV-1a hashing.
func ColorForNamespace(namespace string) string {
	h := fnv.New32a()
	h.Write([]byte(namespace))
	idx := h.Sum32() % uint32(len(namespaceColors))
	return namespaceColors[idx]
}
