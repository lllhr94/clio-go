package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
)

const (
	demoPrompt = "/审批"
	demoTool   = "演示审批"
	demoPace   = 350 * time.Millisecond
)

type demoEngine struct{}

func (demoEngine) Run(ctx context.Context, in agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	if in.Prompt == demoPrompt && len(in.Steps) == 0 {
		return agent.RunResult{Paused: &agent.ToolBatch{
			Calls: []agent.ToolCall{{ID: "demo-approval", Name: demoTool, Arguments: json.RawMessage(`{}`)}},
		}}, nil
	}
	if in.Prompt == demoPrompt {
		return agent.RunResult{}, emit(in.Steps[0].Results[0].Text)
	}
	for _, text := range []string{
		"这是一条离线演示回复。", "\n\n你可以在这段文字出现时点击停止。",
		" 已经收到的文字会保留在会话里，", "重开 Clio 就能继续阅读。",
		"\n\n输入 `/审批` 可以试用批准和拒绝。",
	} {
		select {
		case <-ctx.Done():
			return agent.RunResult{}, ctx.Err()
		case <-time.After(demoPace):
		}
		if err := emit(text); err != nil {
			return agent.RunResult{}, err
		}
	}
	return agent.RunResult{}, nil
}

func demoApproval() session.Tool {
	return session.Tool{
		Spec: agent.ToolSpec{Name: demoTool},
		Prepare: func(context.Context, session.Command, json.RawMessage) (session.PreparedTool, error) {
			return session.PreparedTool{
				Operation: session.Operation{Target: "显示一条演示消息", Specialty: session.Ask, Ceiling: session.Ask},
				Execute:   func(context.Context) (string, error) { return "已批准，演示操作已完成。", nil },
			}, nil
		},
	}
}
