//go:build !windows && !linux && (!ios || !cgo)

package credentials

func (systemStore) Load() ([]byte, error) { return nil, ErrUnsupported }
func (systemStore) Save([]byte) error     { return ErrUnsupported }
