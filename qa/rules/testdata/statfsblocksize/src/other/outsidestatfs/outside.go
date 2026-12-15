// Package outsidestatfs is not teamchat's: the rule does not judge it.
package outsidestatfs

import "golang.org/x/sys/unix"

// Direct reads Bsize, which only a package of teamchat's module is refused.
func Direct(st *unix.Statfs_t) uint64 { return st.Blocks * uint64(st.Bsize) }
