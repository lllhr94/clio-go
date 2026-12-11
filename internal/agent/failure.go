package agent

import (
	"context"
	"errors"
)

var (
	ErrNoKey      = errors.New("这个节点还没有录入 OpenAI 密钥。")
	ErrKeyStore   = errors.New("无法读取这个节点的系统安全存储，请确认已解锁且支持该平台。")
	ErrInvalidKey = errors.New("模型服务拒绝了密钥，请检查密钥并在这个节点重新录入。")
	ErrForbidden  = errors.New("模型服务拒绝了这次请求：密钥可能没有这个模型的权限，或者所在地区不可用。不一定要换密钥。")
	ErrRateLimit  = errors.New("模型服务已限流或额度不足，请稍后重试并检查额度。")
	ErrNetwork    = errors.New("无法连接模型服务，请检查网络后重试。")
	ErrStream     = errors.New("模型回复中途断开，已保留收到的文字，请重试。")
	ErrModel      = errors.New("模型服务未能完成回复，请稍后重试。")
	ErrSave       = errors.New("会话保存失败，请检查节点存储。")
)

// PublicDetail returns only local, fixed messages. Even a known error may
// have been wrapped with a URL, Authorization header or provider response.
func PublicDetail(err error) string {
	for _, known := range []error{ErrNoKey, ErrKeyStore, ErrInvalidKey, ErrForbidden, ErrRateLimit, ErrNetwork, ErrStream, ErrSave} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "回合已中断。"
	}
	return ErrModel.Error()
}
