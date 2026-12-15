// Package goodstatfs sizes a filesystem's blocks by the fragment size, as statfs(2) counts them.
package goodstatfs

import "golang.org/x/sys/unix"

// Free is the blocks an unprivileged writer may use, in bytes.
func Free(st *unix.Statfs_t) uint64 { return st.Bavail * uint64(st.Frsize) }

// Total is the filesystem's size, in bytes.
func Total(st unix.Statfs_t) uint64 { return st.Blocks * uint64(st.Frsize) }

// Other has a Bsize of its own, which is no statfs result.
type Other struct{ Bsize int }

// Mine reads a field that happens to share the name.
func Mine(o Other) int { return o.Bsize }
