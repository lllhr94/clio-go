// Package credentials keeps model service keys in the node's local vault.
package credentials

import "errors"

var (
	ErrMissing     = errors.New("这个节点还没有录入模型服务密钥。")
	ErrUnavailable = errors.New("无法访问系统安全存储，请确认设备已解锁。")
	ErrUnsupported = errors.New("这个平台暂未接入系统安全存储。")
	ErrUnsafeFile  = errors.New("节点数据目录的 .env 必须是当前用户拥有的普通文件，权限设为 600（chmod 600 .env）。")
	ErrInvalidFile = errors.New("节点数据目录的 .env 无法读取，请检查文件内容和访问权限。")
)

// Store is bound to one node and model service. Opening it performs no I/O.
type Store interface {
	Load() ([]byte, error)
	Save([]byte) error
}

type systemStore struct{ account, dir string }

const service = "clio-go.model-key"

func Open(dataDir, nodeID, instance string) Store {
	return systemStore{account: nodeID + "/" + instance, dir: dataDir}
}
