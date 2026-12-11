//go:build probe_pi

package main

import (
	"context"
	"strings"

	"github.com/lllhr94/clio-go/internal/agent/pi"
)

func init() {
	dependencyChecks = append(dependencyChecks, checkPi)
}

func checkPi() string {
	var reply strings.Builder
	err := (pi.Mock{}).Run(context.Background(), nil, "你好，Clio", func(text string) error {
		reply.WriteString(text)
		return nil
	})
	if err != nil {
		return "Pi 失败 · " + err.Error()
	}
	if reply.Len() == 0 {
		return "Pi 失败 · 模拟模型没有回复"
	}
	return "Pi 模拟回复 · " + reply.String()
}
