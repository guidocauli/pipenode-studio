// PipeNode Studio — Guido Cauli

package engine

import "golang.org/x/sys/unix"

func sysTotalMemory() uint64 {
	var si unix.Sysinfo_t
	if err := unix.Sysinfo(&si); err != nil {
		return 0
	}
	return uint64(si.Totalram) * uint64(si.Unit)
}
