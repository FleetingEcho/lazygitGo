//go:build !linux && !windows && !darwin

package app

func privateMemoryOfSelf() uint64 { return 0 }
