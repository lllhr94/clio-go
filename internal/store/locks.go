package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gofrs/flock"
)

const lockRetry = 50 * time.Millisecond

// A Unix flock follows the open inode after a rename or unlink. Take the
// session directory's lock first so replacing owner.lock cannot create a
// second owner. Windows forbids renaming the open lock file.
func trySessionLock(ctx context.Context, dir, sessionID string) (func() error, error) {
	dir = filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(sessionID))))
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	var guard *flock.Flock
	if runtime.GOOS != "windows" {
		guard = flock.New(dir, flock.SetFlag(os.O_RDONLY))
		if owned, err := tryStableLock(ctx, guard, guard.TryLock); err != nil || !owned {
			return nil, err
		}
	}
	file := flock.New(filepath.Join(dir, "owner.lock"))
	release := func() error {
		err := file.Close()
		if guard != nil {
			err = errors.Join(err, guard.Close())
		}
		return err
	}
	if owned, err := tryStableLock(ctx, file, file.TryLock); err != nil || !owned {
		return nil, errors.Join(err, release())
	}
	return release, nil
}

// Retain lock files and their guard directories on disk. Removing either
// requires a quiescent node (all stores and contenders stopped).
func tryStableLock(ctx context.Context, lock *flock.Flock, try func() (bool, error)) (bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		owned, err := try()
		if err != nil || !owned {
			return false, err
		}
		held, err := lock.Stat()
		if err != nil {
			return false, errors.Join(err, lock.Close())
		}
		entry, err := os.Stat(lock.Path())
		if err == nil && os.SameFile(held, entry) {
			return true, nil
		}
		if closeErr := lock.Close(); closeErr != nil {
			return false, errors.Join(err, closeErr)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
}

func waitForLock(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(lockRetry):
		return nil
	}
}
