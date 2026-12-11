package credentials

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
	"golang.org/x/sys/unix"
)

const maxEnvBytes = 1 << 20

func (s systemStore) envName() []byte {
	return fmt.Appendf(nil, "CLIO_MODEL_KEY_%X", sha256.Sum256([]byte(s.account)))
}

func (s systemStore) Load() ([]byte, error) {
	data, err := readEnv(s.dir)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	_, _, value, err := findEnv(data, s.envName())
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.AppendDecode(nil, value)
	if err != nil {
		clear(key)
		return nil, ErrInvalidFile
	}
	return key, nil
}

func (s systemStore) Save(record []byte) error {
	// Serialize updates to the shared .env without locking its replaceable inode.
	lock := flock.New(s.dir, flock.SetFlag(os.O_RDONLY))
	if err := lock.Lock(); err != nil {
		return ErrInvalidFile
	}
	defer lock.Close()
	data, err := readEnv(s.dir)
	if err != nil && !errors.Is(err, ErrMissing) {
		return err
	}
	defer clear(data)
	name := s.envName()
	start, end, _, err := findEnv(data, name)
	if err != nil && !errors.Is(err, ErrMissing) {
		return err
	}
	prefix, suffix := data, []byte(nil)
	if err == nil {
		prefix, suffix = data[:start], data[end:]
	}
	entry := append(name, '=')
	entry = base64.StdEncoding.AppendEncode(entry, record)
	defer clear(entry)
	if len(prefix)+len(entry)+len(suffix)+2 > maxEnvBytes {
		return ErrInvalidFile
	}
	tmp, err := os.CreateTemp(s.dir, ".env.clio-*")
	if err != nil {
		return ErrInvalidFile
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := tmp.Chmod(0600); err != nil {
		return ErrInvalidFile
	}
	var separator []byte
	if len(prefix) > 0 && prefix[len(prefix)-1] != '\n' {
		separator = []byte("\n")
	}
	if len(suffix) == 0 {
		suffix = []byte("\n")
	}
	for _, part := range [][]byte{prefix, separator, entry, suffix} {
		if _, err := tmp.Write(part); err != nil {
			return ErrInvalidFile
		}
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		return ErrInvalidFile
	}
	if err := os.Rename(tmp.Name(), filepath.Join(s.dir, ".env")); err != nil {
		return ErrInvalidFile
	}
	return nil
}

func readEnv(dir string) ([]byte, error) {
	path := filepath.Join(dir, ".env")
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, ErrMissing
	}
	if errors.Is(err, unix.ELOOP) {
		return nil, ErrUnsafeFile
	}
	if err != nil {
		return nil, ErrInvalidFile
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return nil, ErrInvalidFile
	}
	if stat.Mode != unix.S_IFREG|0600 || stat.Uid != uint32(os.Geteuid()) {
		return nil, ErrUnsafeFile
	}
	data, err := io.ReadAll(io.LimitReader(file, maxEnvBytes+1))
	if err != nil || len(data) > maxEnvBytes {
		clear(data)
		return nil, ErrInvalidFile
	}
	return data, nil
}

// Clio's .env entries are literal NAME=base64 records. Leave all other
// settings and comments alone and never expand or execute their contents.
func findEnv(data, name []byte) (start, end int, value []byte, err error) {
	offset := 0
	for candidate := range bytes.SplitSeq(data, []byte("\n")) {
		lineStart := offset
		offset += len(candidate) + 1
		key, val, found := bytes.Cut(bytes.TrimSpace(candidate), []byte("="))
		if !found || !bytes.Equal(bytes.TrimSpace(key), name) {
			continue
		}
		if value != nil || len(bytes.TrimSpace(val)) == 0 {
			return 0, 0, nil, ErrInvalidFile
		}
		start, end, value = lineStart, lineStart+len(candidate), bytes.TrimSpace(val)
	}
	if value == nil {
		return 0, 0, nil, ErrMissing
	}
	return start, end, value, nil
}
