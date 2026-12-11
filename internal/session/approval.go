package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
)

type Level string

const (
	Deny  Level = "deny"
	Ask   Level = "ask"
	Allow Level = "allow"
)

// Operation describes the exact target (including its identity or revision)
// and normalized parameters that a node-bound tool will use. Both levels
// come from the node's configuration.
type Operation struct {
	Target, Parameters string
	Specialty, Ceiling Level
}

func (op Operation) level() Level {
	switch {
	case op.Specialty != Ask && op.Specialty != Allow, op.Ceiling != Ask && op.Ceiling != Allow:
		return Deny
	case op.Specialty == Ask || op.Ceiling == Ask:
		return Ask
	default:
		return Allow
	}
}

type PreparedTool struct {
	Operation
	// Execute must honor cancellation and return after stopping the operation.
	// Return ErrUncertainToolEffect if the effect may have happened and the
	// tool cannot confirm the outcome.
	Execute func(context.Context) (string, error)
	Release func()
}

// Prepare validates the model's arguments and binds Execute to the exact
// operation it describes. When a target or policy can change concurrently,
// the tool must enforce the binding at use or hold its guard through Execute.
// Prepare itself must be safe to repeat, including when the tool is denied.
type Tool struct {
	Spec    agent.ToolSpec
	Prepare func(context.Context, Command, json.RawMessage) (PreparedTool, error)
}

type ApprovalState string

const (
	Pending  ApprovalState = "pending"
	Approved ApprovalState = "approved"
	Denied   ApprovalState = "denied"
	Voided   ApprovalState = "voided"

	MaxCrashRestarts = 3
)

type Approval struct {
	ID, CallID, Tool string
	Operation        Operation
	State            ApprovalState
}

type Decision struct {
	SessionID, RequestID, ApprovalID string
	Answer                           ApprovalState
}

var (
	ErrApprovalNotFound    = errors.New("审批不存在。")
	ErrUncertainToolEffect = errors.New("工具报告操作可能已生效，已停止续跑。")
)

const (
	toolSkipped        = "同批工具调用未执行。"
	toolDenied         = "用户拒绝了审批，工具未执行。"
	toolBlocked        = "当前档位不允许执行此工具。"
	toolUnavailable    = "工具不可用或参数无效，调用未执行。"
	UnknownToolOutcome = "工具可能已经执行，结果未知。"
)

// ToolProgress is private to the node. A batch's results are an ordered prefix
// of its calls. InFlight marks the next call before crossing the effect boundary.
type ToolProgress struct {
	Steps    []agent.ToolStep
	InFlight bool
}

func (p *ToolProgress) NextCall() (agent.ToolCall, bool) {
	if len(p.Steps) != 0 {
		step := p.Steps[len(p.Steps)-1]
		if len(step.Results) < len(step.Batch.Calls) {
			return step.Batch.Calls[len(step.Results)], true
		}
	}
	return agent.ToolCall{}, false
}

func (p *ToolProgress) result(call agent.ToolCall, text string, failed bool) {
	step := &p.Steps[len(p.Steps)-1]
	step.Results = append(step.Results, agent.ToolResult{CallID: call.ID, Text: text, IsError: failed})
	p.InFlight = false
}

// CloseUnfinished supplies paired results after interruption or failure. Only
// the call with a committed execution marker can have an unknown outcome.
func (p *ToolProgress) CloseUnfinished() bool {
	call, ok := p.NextCall()
	if !ok {
		return false
	}
	first := toolSkipped
	if p.InFlight {
		first = UnknownToolOutcome
	}
	p.result(call, first, true)
	p.skipRemaining()
	return true
}

func (p *ToolProgress) skipRemaining() {
	for call, ok := p.NextCall(); ok; call, ok = p.NextCall() {
		p.result(call, toolSkipped, true)
	}
}

type ApprovalAdvance struct {
	ID          string
	Progress    ToolProgress
	Void        bool
	Replacement *Approval
}

type turnRunner struct {
	repo   Repository
	engine agent.Engine
	cmd    Command
	turn   Turn
	tools  []Tool
}

func (r turnRunner) prepare(ctx context.Context, call agent.ToolCall) (PreparedTool, string) {
	for _, tool := range r.tools {
		if tool.Spec.Name != call.Name || tool.Prepare == nil {
			continue
		}
		prepared, err := tool.Prepare(ctx, r.cmd, bytes.Clone(call.Arguments))
		switch {
		case err != nil:
			return prepared, toolUnavailable
		case prepared.level() == Deny:
			return prepared, toolBlocked
		case strings.TrimSpace(prepared.Target) == "" || prepared.Execute == nil:
			return prepared, toolUnavailable
		default:
			return prepared, ""
		}
	}
	return PreparedTool{}, toolUnavailable
}

func validBatch(batch *agent.ToolBatch) bool {
	ids := make(map[string]bool, len(batch.Calls))
	for _, call := range batch.Calls {
		var args map[string]json.RawMessage
		if strings.TrimSpace(call.ID) == "" || strings.TrimSpace(call.Name) == "" || ids[call.ID] ||
			json.Unmarshal(call.Arguments, &args) != nil || args == nil {
			return false
		}
		ids[call.ID] = true
	}
	return len(ids) != 0
}

func (r turnRunner) run(ctx context.Context, progress ToolProgress) (Turn, error) {
	history, err := r.repo.History(ctx, r.cmd)
	if err != nil {
		return r.finish(ctx, agent.ErrSave)
	}
	input := agent.RunInput{History: history, Prompt: r.cmd.Prompt,
		StartedAtMS: r.turn.StartedAtMS, TimeZone: r.turn.TimeZone, UTCOffsetSeconds: r.turn.UTCOffsetSeconds}
	for _, tool := range r.tools {
		input.Tools = append(input.Tools, tool.Spec)
	}
	for {
		if err := r.checkStop(ctx); err != nil {
			return r.finish(ctx, err)
		}
		reserved, err := r.repo.ReserveModelCall(ctx, r.cmd)
		if err != nil {
			if ctx.Err() != nil {
				return r.finish(ctx, ctx.Err())
			}
			return r.finish(ctx, agent.ErrSave)
		}
		if !reserved {
			return r.finish(ctx, agent.ErrTurnStepLimit)
		}
		input.Steps = progress.Steps
		result, err := runBatched(ctx, r.engine, input, func(text string) error {
			return r.repo.Delta(context.WithoutCancel(ctx), r.cmd, text)
		}, func() error { return r.checkStop(ctx) })
		if err != nil || result.Paused == nil {
			return r.finish(ctx, err)
		}
		if !validBatch(result.Paused) {
			return r.finish(ctx, agent.ErrModel)
		}
		progress.Steps = append(progress.Steps, agent.ToolStep{Batch: *result.Paused})
		if err := r.repo.SaveTools(ctx, r.cmd, progress, true); err != nil {
			return r.finish(ctx, agent.ErrSave)
		}
		for call, ok := progress.NextCall(); ok; call, ok = progress.NextCall() {
			if err := ctx.Err(); err != nil {
				return r.finish(ctx, err)
			}
			if err := r.checkStop(ctx); err != nil {
				return r.finish(ctx, err)
			}
			turn, err := r.handleCall(ctx, &progress, call)
			if err != nil {
				return r.finish(ctx, agent.ErrSave)
			}
			if turn.Status == WaitingApproval || turn.Status == Failed || turn.Status == Interrupted {
				return turn, nil
			}
		}
	}
}

func (r turnRunner) handleCall(ctx context.Context, p *ToolProgress, call agent.ToolCall) (Turn, error) {
	tool, blocked := r.prepare(ctx, call)
	if tool.Release != nil {
		defer tool.Release()
	}
	switch {
	case blocked != "":
		p.result(call, blocked, true)
	case tool.level() == Ask:
		return r.repo.Pause(ctx, r.cmd, Approval{CallID: call.ID, Tool: call.Name, Operation: tool.Operation})
	default:
		p.InFlight = true
		if err := r.repo.SaveTools(ctx, r.cmd, *p, false); err != nil {
			return Turn{}, err
		}
		return r.execute(ctx, p, call, tool, false)
	}
	return Turn{}, r.repo.SaveTools(context.WithoutCancel(ctx), r.cmd, *p, false)
}

func (r turnRunner) execute(ctx context.Context, p *ToolProgress, call agent.ToolCall, tool PreparedTool, skipSiblings bool) (Turn, error) {
	text, failed := toolSkipped, true
	var detail string
	var uncertain bool
	if ctx.Err() == nil {
		// Wait for cancellation to stop the operation before releasing its guard.
		toolCtx, cancel := context.WithTimeoutCause(ctx, agent.DefaultToolTimeout, agent.ErrToolTimeout)
		output, err, stopErr := r.runTool(toolCtx, tool.Execute)
		cause := context.Cause(toolCtx)
		cancel()
		if stopErr != nil && err != nil {
			// Leave the execution marker for Finish to pair the unfinished call.
			return Turn{}, stopErr
		}
		switch {
		case errors.Is(err, ErrUncertainToolEffect):
			detail, uncertain = ErrUncertainToolEffect.Error(), true
		// A tool that reports success did finish, even at the deadline.
		case err != nil && cause == agent.ErrToolTimeout:
			detail = agent.PublicToolDetail(cause)
		case err != nil:
			detail = agent.PublicToolDetail(err)
		}
		if detail != "" {
			text = detail
		} else {
			text, failed = output, false
		}
	}
	p.result(call, text, failed)
	if uncertain || skipSiblings {
		p.skipRemaining()
	}
	if detail != "" {
		return r.repo.RecordToolFailure(context.WithoutCancel(ctx), r.cmd, *p, detail, uncertain)
	}
	return Turn{}, r.repo.SaveTools(context.WithoutCancel(ctx), r.cmd, *p, false)
}

func (r turnRunner) runTool(ctx context.Context, execute func(context.Context) (string, error)) (string, error, error) {
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	type outcome struct {
		text string
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		text, err := execute(runCtx)
		done <- outcome{text, err}
	}()
	ticks := time.NewTicker(turnPollInterval)
	defer ticks.Stop()
	for {
		select {
		case out := <-done:
			return out.text, out.err, nil
		case <-ticks.C:
			if err := r.checkStop(ctx); err != nil {
				cancel(err)
				out := <-done
				return out.text, out.err, err
			}
		}
	}
}

// Decide is the trusted node entry point for approval answers. A transport
// must authenticate the operator before calling it. Tool callbacks have no
// answer entry point or repository handle.
func Decide(ctx context.Context, repo Repository, engine agent.Engine, d Decision, tools ...Tool) (turn Turn, err error) {
	if strings.TrimSpace(d.SessionID) == "" || strings.TrimSpace(d.RequestID) == "" || strings.TrimSpace(d.ApprovalID) == "" ||
		(d.Answer != Approved && d.Answer != Denied) {
		return Turn{}, errors.New("session, request, approval ID and a valid answer are required")
	}
	turn, release, err := repo.ClaimDecision(ctx, d)
	if err != nil || release == nil {
		return turn, err
	}
	defer func() { err = errors.Join(err, release()) }()
	cmd := Command{SessionID: d.SessionID, RequestID: d.RequestID, Prompt: turn.Prompt, TimeZone: turn.TimeZone}
	r := turnRunner{repo: repo, engine: engine, cmd: cmd, turn: turn, tools: tools}
	if err := r.checkStop(ctx); err != nil {
		if errors.Is(err, ErrStopped) {
			return r.finish(ctx, err)
		}
		return turn, err
	}
	p, err := repo.ReadTools(ctx, r.cmd)
	if err != nil {
		return turn, err
	}
	call, ok := p.NextCall()
	if !ok || turn.Approval == nil || call.ID != turn.Approval.CallID || call.Name != turn.Approval.Tool {
		return turn, agent.ErrSave
	}
	turn, err = r.applyAnswer(ctx, *turn.Approval, &p, call)
	if err != nil {
		if turn.Status == Active {
			return r.finish(ctx, agent.ErrSave)
		}
		return turn, err
	}
	if turn.Status == WaitingApproval || turn.Status == Failed || turn.Status == Interrupted {
		return turn, nil
	}
	return r.run(ctx, p)
}

func (r turnRunner) applyAnswer(ctx context.Context, approval Approval, p *ToolProgress, call agent.ToolCall) (Turn, error) {
	advance := ApprovalAdvance{ID: approval.ID}
	if approval.State == Denied {
		p.result(call, toolDenied, true)
		p.skipRemaining()
	} else {
		tool, blocked := r.prepare(ctx, call)
		if tool.Release != nil {
			defer tool.Release()
		}
		if blocked == "" && tool.Operation == approval.Operation {
			p.InFlight = true
			advance.Progress = *p
			turn, err := r.repo.AdvanceApproval(ctx, r.cmd, advance)
			if err != nil || turn.Status == Interrupted {
				return turn, err
			}
			outcome, err := r.execute(ctx, p, call, tool, true)
			if err != nil {
				return turn, err
			}
			return outcome, nil
		}
		advance.Void = true
		if blocked == "" {
			advance.Replacement = &Approval{CallID: call.ID, Tool: call.Name, Operation: tool.Operation}
		} else {
			p.result(call, blocked, true)
			p.skipRemaining()
		}
	}
	advance.Progress = *p
	return r.repo.AdvanceApproval(ctx, r.cmd, advance)
}
