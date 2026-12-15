// Package unix is a stand-in for golang.org/x/sys/unix, with the one struct the rule names.
package unix

// Statfs_t is statfs(2)'s answer: counts of blocks in units of Frsize, and the I/O size Bsize.
type Statfs_t struct {
	Bsize, Frsize int64
	Blocks, Bavail uint64
}

// Statfs fills buf for path.
func Statfs(_ string, _ *Statfs_t) error { return nil }
