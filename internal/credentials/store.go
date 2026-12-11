// Package credentials keeps model service keys in this device's OS vault.
package credentials

import "errors"

var (
	ErrMissing     = errors.New("这个节点还没有录入模型服务密钥。")
	ErrUnavailable = errors.New("无法访问系统安全存储，请确认设备已解锁。")
	ErrUnsupported = errors.New("这个平台暂未接入系统安全存储。")
)

// Store is bound to one node and model service. Opening it performs no I/O.
type Store interface {
	Load() ([]byte, error)
	Save([]byte) error
}

type systemStore struct{ account string }

const service = "clio-go.model-key"

func OpenAI(nodeID string) Store { return systemStore{account: nodeID + "/openai"} }
