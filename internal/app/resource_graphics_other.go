//go:build !darwin

package app

// Only macOS reports the graphics driver's memory apart from the rest.
func graphicsDriverMemory() uint64 { return 0 }
