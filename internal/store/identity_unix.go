//go:build unix

package store

import (
	"os"
	"syscall"
)

func identifyFile(path string) (fileID, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileID{}, err
	}
	if !info.Mode().IsRegular() {
		return fileID{}, &os.PathError{Op: "identify", Path: path, Err: errNotRegular}
	}
	stat := info.Sys().(*syscall.Stat_t)
	return fileID{volume: uint64(stat.Dev), index: uint64(stat.Ino)}, nil
}
