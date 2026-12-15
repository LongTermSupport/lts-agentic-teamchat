// Package badstatfs sizes a filesystem's blocks by the I/O size, where it must use Frsize.
package badstatfs

import (
	"syscall"

	"golang.org/x/sys/unix"
)

func size(blocks, unit uint64) uint64 { return blocks * unit }

// Direct is the defect: the count times Bsize.
func Direct(st *unix.Statfs_t) uint64 {
	return st.Blocks * uint64(st.Bsize) // want `Bsize of a statfs result`
}

// Travelled lets the size reach the product through a variable and a call, where a rule that
// follows the multiplication would lose it.
func Travelled(st unix.Statfs_t) uint64 {
	bsize := uint64(st.Bsize) // want `Bsize of a statfs result`
	return size(st.Bavail, bsize)
}

// Guard reads it only to refuse a zero, which is the same wrong field.
func Guard(st unix.Statfs_t) bool {
	return st.Bsize <= 0 // want `Bsize of a statfs result`
}

// Syscall is the standard library's struct.
func Syscall(st *syscall.Statfs_t) int64 {
	return int64(st.Bsize) // want `Bsize of a statfs result`
}
