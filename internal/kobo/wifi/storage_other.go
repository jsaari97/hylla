//go:build !darwin && !linux

package wifi

import (
	"errors"
	"os"
)

var errUnsupported = errors.New("sample transfer requires Linux or macOS")

func available(*os.Root) (uint64, error)     { return 0, errUnsupported }
func (offer) publish(*os.Root, string) error { return errUnsupported }

func inode(os.FileInfo) uint64 { return 0 }
