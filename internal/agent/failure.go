package agent

import (
	"context"
	"errors"
	"io/fs"
	"runtime"
	"syscall"

	"github.com/lllhr94/clio-go/internal/credentials"
)

var (
	ErrNoService      = errors.New("请先选择模型服务（--service）。")
	ErrNoModel        = errors.New("请先选择模型（--model）。")
	ErrUnknownService = errors.New("不支持这个模型服务类型，请运行 providers 查看可用类型。")
	ErrUnknownModel   = errors.New("所选模型不在这家模型服务的目录里，请运行 providers 查看可用模型。")
	ErrServiceAddress = errors.New("请输入有效的 HTTP 或 HTTPS 模型服务地址，地址中不能包含用户名、密码、查询参数或片段。")
	ErrInsecureHTTP   = errors.New("此连接不能使用明文 HTTP。请使用 HTTPS、Clio 加密连接或回环地址。局域网 HTTP 只适用于无密钥服务。")
	ErrNoKey          = errors.New("这个节点还没有为所选模型服务录入密钥，请先配置（key-set）。")
	ErrKeyBinding     = errors.New("模型服务地址与密钥绑定的来源不同，请核对地址后重新录入密钥。")
	ErrKeyStore       = errors.New("无法读取这个节点的系统安全存储，请确认已解锁且支持该平台。")
	ErrInvalidKey     = errors.New("模型服务拒绝了密钥，请检查密钥并在这个节点重新录入。")
	ErrForbidden      = errors.New("模型服务拒绝了这次请求：密钥可能没有这个模型的权限，或者所在地区不可用。不一定要换密钥。")
	ErrRateLimit      = errors.New("模型服务已限流或额度不足，请稍后重试并检查额度。")
	ErrNetwork        = errors.New("无法连接模型服务，请检查网络后重试。")
	ErrStream         = errors.New("模型回复中途断开，已保留收到的文字，请重试。")
	ErrModel          = errors.New("模型服务未能完成回复，请稍后重试。")
	ErrSave           = errors.New("会话保存失败，请检查节点存储。")
)

// PublicDetail returns only local, fixed messages. Even a known error may
// have been wrapped with a URL, Authorization header or provider response.
func PublicDetail(err error) string {
	if errors.Is(err, ErrTurnStepLimit) {
		return ErrTurnStepLimit.Error()
	}
	return publicDetail(err, ErrModel.Error())
}

// PublicToolDetail uses fixed messages for recognized causes. Wrapped tool
// errors can include paths, credentials or subprocess output.
func PublicToolDetail(err error) string {
	const (
		windowsHandleDiskFull = syscall.Errno(39)  // ERROR_HANDLE_DISK_FULL
		windowsDiskFull       = syscall.Errno(112) // ERROR_DISK_FULL
	)
	switch {
	case errors.Is(err, syscall.ENOSPC), runtime.GOOS == "windows" &&
		(errors.Is(err, windowsDiskFull) || errors.Is(err, windowsHandleDiskFull)):
		return "工具执行失败，存储空间不足。"
	case errors.Is(err, fs.ErrPermission):
		return "工具执行失败，权限不足。"
	case errors.Is(err, fs.ErrNotExist):
		return "工具执行失败，操作对象不存在。"
	case errors.Is(err, fs.ErrExist):
		return "工具执行失败，操作对象已存在。"
	case errors.Is(err, ErrToolTimeout):
		return ErrToolTimeout.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return "工具执行超时。"
	case errors.Is(err, context.Canceled):
		return "工具执行已取消。"
	}
	return publicDetail(err, "工具执行失败。")
}

func publicDetail(err error, fallback string) string {
	for _, known := range []error{ErrNoService, ErrNoModel, ErrNoKey, ErrKeyBinding,
		credentials.ErrUnsafeFile, credentials.ErrInvalidFile, credentials.ErrInvalidRecord,
		ErrUnknownModel, ErrUnknownService, ErrServiceAddress, ErrInsecureHTTP, ErrKeyStore, ErrInvalidKey, ErrForbidden, ErrRateLimit, ErrNetwork, ErrStream, ErrSave} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "回合已中断。"
	}
	return fallback
}
