//go:build !windows

package credentials

func ListInstances(string) ([]string, error) { return nil, ErrUnsupported }
func DeleteInstance(string, string) error    { return ErrUnsupported }
