//go:build ios && cgo

package credentials

import "github.com/keybase/go-keychain"

func (s systemStore) item() keychain.Item {
	item := keychain.NewItem()
	item.SetSecClass(keychain.SecClassGenericPassword)
	item.SetService(service)
	item.SetAccount(s.account)
	item.SetSynchronizable(keychain.SynchronizableNo)
	return item
}

func (s systemStore) Load() ([]byte, error) {
	query := s.item()
	query.SetMatchLimit(keychain.MatchLimitOne)
	query.SetReturnData(true)
	items, err := keychain.QueryItem(query)
	if err != nil {
		return nil, ErrUnavailable
	}
	if len(items) == 0 {
		return nil, ErrMissing
	}
	return items[0].Data, nil
}

func (s systemStore) Save(key []byte) error {
	item := s.item()
	item.SetData(key)
	item.SetAccessible(keychain.AccessibleWhenUnlockedThisDeviceOnly)
	err := keychain.AddItem(item)
	if err == keychain.ErrorDuplicateItem {
		update := keychain.NewItem()
		update.SetData(key)
		update.SetAccessible(keychain.AccessibleWhenUnlockedThisDeviceOnly)
		err = keychain.UpdateItem(s.item(), update)
	}
	if err != nil {
		return ErrUnavailable
	}
	return nil
}
