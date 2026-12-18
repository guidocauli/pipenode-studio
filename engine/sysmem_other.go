// PipeNode Studio — Guido Cauli

//go:build !linux && !darwin && !windows

package engine

func sysTotalMemory() uint64 { return 0 }
