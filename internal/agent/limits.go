package agent

import (
	"fmt"
	"time"
)

const (
	DefaultTurnModelCalls = 100
	DefaultToolTimeout    = 10 * time.Minute
)

var (
	ErrTurnStepLimit = fmt.Errorf("这一轮步数超过上限（%d 步），已停止", DefaultTurnModelCalls)
	ErrToolTimeout   = fmt.Errorf("工具执行超时（%d 分钟），已取消", DefaultToolTimeout/time.Minute)
)
