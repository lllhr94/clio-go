package credentials

import (
	"errors"
	"strings"

	"github.com/danieljoos/wincred"
)

func (s systemStore) Load() ([]byte, error) {
	item, err := wincred.GetGenericCredential(service + "/" + s.account)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, ErrMissing
	}
	if err != nil {
		return nil, ErrUnavailable
	}
	return item.CredentialBlob, nil
}

// ListInstances lists only this node's model service targets. Credential
// blobs returned by Windows are discarded here and never cross the vault.
func ListInstances(nodeID string) ([]string, error) {
	prefix := service + "/" + nodeID + "/"
	items, err := wincred.FilteredList(prefix + "*")
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, ErrUnavailable
	}
	var ids []string
	for _, item := range items {
		clear(item.CredentialBlob)
		if id, ok := strings.CutPrefix(item.TargetName, prefix); ok && ValidInstance(id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func DeleteInstance(nodeID, instance string) error {
	item := wincred.NewGenericCredential(service + "/" + nodeID + "/" + instance)
	if err := item.Delete(); err != nil && !errors.Is(err, wincred.ErrElementNotFound) {
		return ErrUnavailable
	}
	return nil
}

func (s systemStore) Save(key []byte) error {
	if len(key) > 2560 {
		return ErrKeyTooLarge
	}
	item := wincred.NewGenericCredential(service + "/" + s.account)
	item.Persist = wincred.PersistLocalMachine
	item.CredentialBlob = key
	if err := item.Write(); err != nil {
		return ErrUnavailable
	}
	return nil
}
