// PipeNode Studio — Guido Cauli
//
// Memoria fisica della macchina, per lo scheduler delle risorse e per i
// limiti delle richieste del motore Nextflow in locale.

package engine

import "sync"

var (
	totalMemOnce sync.Once
	totalMem     uint64
)

// TotalMemory è la memoria fisica totale in byte (0 = sconosciuta).
func TotalMemory() uint64 {
	totalMemOnce.Do(func() { totalMem = sysTotalMemory() })
	return totalMem
}
