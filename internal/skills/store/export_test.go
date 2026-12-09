package store

import "os"

// FailRename makes every rename fail with err until the returned function is called.
func FailRename(err error) (restore func()) {
	old := rename
	rename = func(string, string) error { return err }
	return func() { rename = old }
}

// FailSymlink makes every symlink fail with err until the returned function is called.
func FailSymlink(err error) (restore func()) {
	old := symlink
	symlink = func(string, string) error { return err }
	return func() { symlink = old }
}

// FailReadDirAfter lets n directory listings through, then fails every one with err, until the
// returned function is called.
func FailReadDirAfter(n int, err error) (restore func()) {
	old := readDir
	readDir = func(name string) ([]os.DirEntry, error) {
		if n > 0 {
			n--
			return old(name)
		}
		return nil, err
	}
	return func() { readDir = old }
}

// FailMkdirTemp makes every temporary directory fail with err until the returned function is called.
func FailMkdirTemp(err error) (restore func()) {
	old := mkdirTemp
	mkdirTemp = func(string, string) (string, error) { return "", err }
	return func() { mkdirTemp = old }
}
