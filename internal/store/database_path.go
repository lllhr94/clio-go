package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/gofrs/flock"
)

type fileID struct{ volume, index uint64 }

var (
	errNotRegular  = errors.New("not a regular file")
	errNoFileID    = errors.New("filesystem did not provide a file index")
	errFileChanged = errors.New("database file changed while opening or acquiring a session lock")
	createMu       sync.Mutex
)

type databaseBinding struct {
	path    string
	lockDir string
	id      fileID
	lease   *flock.Flock
}

func (b databaseBinding) check() error { return checkIdentity(b.path, b.id) }

func checkIdentity(path string, expected fileID) error {
	current, err := identifyFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist), errors.Is(err, errNotRegular), err == nil && current != expected:
		return errFileChanged
	default:
		return err
	}
}

func identifyOrCreate(path string) (fileID, error) {
	// Close the initial empty file before any other Open in this process can
	// use it. On Unix, closing an extra descriptor can drop SQLite's locks.
	createMu.Lock()
	defer createMu.Unlock()
	id, err := identifyFile(path)
	if !errors.Is(err, os.ErrNotExist) {
		return id, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err == nil {
		if err := file.Close(); err != nil {
			return fileID{}, err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return fileID{}, err
	}
	return identifyFile(path)
}

func bindDatabase(ctx context.Context, requested string) (databaseBinding, error) {
	id, err := identifyOrCreate(requested)
	if err != nil {
		return databaseBinding{}, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return databaseBinding{}, err
	}
	dir := filepath.Join(config, "clio-go", "store-locks", fmt.Sprintf("%x-%x", id.volume, id.index))
	leases := filepath.Join(dir, "leases")
	if err := os.MkdirAll(leases, 0o700); err != nil {
		return databaseBinding{}, err
	}
	gate := namespaceLock(dir)
	for {
		ok, err := tryStableLock(ctx, gate, gate.TryLock)
		if err != nil {
			return databaseBinding{}, err
		}
		if ok {
			break
		}
		if err := waitForLock(ctx); err != nil {
			return databaseBinding{}, err
		}
	}
	binding, err := bindPath(ctx, requested, id, dir, leases)
	if closeErr := gate.Close(); closeErr != nil {
		if binding.lease != nil {
			closeErr = errors.Join(closeErr, binding.lease.Close())
		}
		return databaseBinding{}, errors.Join(err, closeErr)
	}
	return binding, err
}

func namespaceLock(dir string) *flock.Flock {
	if runtime.GOOS == "windows" {
		return flock.New(filepath.Join(dir, "namespace.lock"))
	}
	return flock.New(dir, flock.SetFlag(os.O_RDONLY))
}

// This runs under the identity directory's gate. SQLite derives WAL and SHM
// names from its input path, so every Store for this identity uses one name.
func bindPath(ctx context.Context, requested string, id fileID, dir, leases string) (databaseBinding, error) {
	if err := checkIdentity(requested, id); err != nil {
		return databaseBinding{}, err
	}
	record := filepath.Join(dir, "database-path")
	previous, err := os.ReadFile(record)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return databaseBinding{}, err
	}
	path := string(previous)
	lease := namespaceLock(leases)
	if path == "" || errors.Is(checkIdentity(path, id), errFileChanged) {
		path, err = rebindPath(ctx, lease, record, requested, path, id)
		if err != nil {
			return databaseBinding{}, err
		}
	}
	if err := checkIdentity(path, id); err != nil {
		return databaseBinding{}, err
	}
	if ok, err := tryStableLock(ctx, lease, lease.TryRLock); err != nil || !ok {
		return databaseBinding{}, errors.Join(errors.New("could not lease the database path"), err)
	}
	return databaseBinding{path: path, lockDir: dir, id: id, lease: lease}, nil
}

func rebindPath(ctx context.Context, lease *flock.Flock, record, requested, previous string, id fileID) (_ string, err error) {
	if ok, err := tryStableLock(ctx, lease, lease.TryLock); err != nil || !ok {
		return "", errors.Join(errors.New("the previous database path is still in use"), err)
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	if previous != "" {
		if _, err := os.Stat(previous + "-wal"); !errors.Is(err, os.ErrNotExist) {
			return "", errors.Join(errors.New("cannot move the database binding while the previous WAL exists"), err)
		}
	}
	path, err := filepath.EvalSymlinks(requested)
	if err != nil {
		return "", err
	}
	if err := checkIdentity(path, id); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(record), "database-path-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.WriteString(path)
	if err := errors.Join(writeErr, tmp.Sync(), tmp.Close()); err != nil {
		return "", err
	}
	return path, os.Rename(tmp.Name(), record)
}
