package credentials

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

const (
	MaxKeyBytes  = 2560
	recordPrefix = "clio-model-key-v1\n"
)

var (
	ErrInvalidKey    = errors.New("请输入单行有效密钥。")
	ErrInvalidRecord = errors.New("模型服务的密钥记录无效，请重新录入。")
	ErrKeyTooLarge   = errors.New("密钥和模型服务地址超过 Windows 凭据管理器允许的大小。")
)

// ModelKey is saved as one record so an endpoint edit and a key rotation
// cannot be observed separately, even by a concurrent reader.
type ModelKey struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url,omitempty"`
	Origin   string `json:"origin"`
	Key      []byte `json:"key,omitempty"`
	Keyless  bool   `json:"keyless,omitempty"`
	Model    string `json:"model,omitempty"` // default chosen for this instance on the client
}

func ValidInstance(id string) bool {
	if len(id) == 0 || len(id) > 64 || id[0] < 'a' || id[0] > 'z' {
		return false
	}
	return strings.IndexFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-')
	}) < 0
}

func (r ModelKey) Save(vault Store) error {
	if !r.validKey() {
		return ErrInvalidKey
	}
	if r.Provider == "" || r.Origin == "" {
		return ErrInvalidRecord
	}
	payload, err := json.Marshal(r)
	if err != nil {
		return ErrInvalidRecord
	}
	defer clear(payload)
	record := append([]byte(recordPrefix), payload...)
	defer clear(record)
	return vault.Save(record)
}

func LoadModelKey(vault Store, instance string) (ModelKey, error) {
	data, err := vault.Load()
	if err != nil {
		return ModelKey{}, err
	}
	if len(data) == 0 {
		return ModelKey{}, ErrMissing
	}
	defer clear(data)
	var r ModelKey
	if payload, ok := bytes.CutPrefix(data, []byte(recordPrefix)); ok {
		if json.Unmarshal(payload, &r) == nil && r.Provider != "" && r.Origin != "" && r.validKey() {
			return r, nil
		}
		clear(r.Key)
	} else if instance == "openai" && validKey(data) {
		// The previous CLI stored the raw key only in the openai slot and
		// used it exclusively for this official origin.
		return ModelKey{Provider: "openai", Origin: "https://api.openai.com:443", Key: bytes.Clone(data)}, nil
	}
	return ModelKey{}, ErrInvalidRecord
}

func (r ModelKey) validKey() bool {
	if r.Keyless {
		return len(r.Key) == 0
	}
	return validKey(r.Key)
}

func validKey(key []byte) bool {
	return len(key) > 0 && len(key) <= MaxKeyBytes && !bytes.Equal(key, []byte("[REDACTED]")) &&
		len(bytes.Trim(key, "*")) > 0 && bytes.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) < 0
}
