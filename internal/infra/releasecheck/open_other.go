//go:build !unix

package releasecheck

import "os"

func openExisting(root *os.Root, name string, flags int) (*os.File, error) {
	return root.OpenFile(name, flags, 0)
}
