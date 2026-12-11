package credentials

import (
	"errors"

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
