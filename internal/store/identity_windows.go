package store

import (
	"os"

	"golang.org/x/sys/windows"
)

func identifyFile(path string) (fileID, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fileID{}, err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return fileID{}, &os.PathError{Op: "identify", Path: path, Err: err}
	}
	defer windows.CloseHandle(handle)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return fileID{}, &os.PathError{Op: "identify", Path: path, Err: err}
	}
	index := uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return fileID{}, &os.PathError{Op: "identify", Path: path, Err: errNotRegular}
	}
	if index == 0 || index == ^uint64(0) {
		return fileID{}, &os.PathError{Op: "identify", Path: path, Err: errNoFileID}
	}
	return fileID{volume: uint64(info.VolumeSerialNumber), index: index}, nil
}
