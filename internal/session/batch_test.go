package session

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
)

type scriptedEngine func(context.Context, func(string) error) error

func (f scriptedEngine) Run(ctx context.Context, _ agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	return agent.RunResult{}, f(ctx, emit)
}

func TestBatchesFlushOnTimerAndReturn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		engine := scriptedEngine(func(_ context.Context, emit func(string) error) error {
			for _, s := range []string{"甲", "乙", "丙"} {
				if err := emit(s); err != nil {
					return err
				}
				time.Sleep(time.Millisecond)
			}
			time.Sleep(150 * time.Millisecond)
			if err := emit("丁"); err != nil {
				return err
			}
			return agent.ErrStream
		})
		var batches []string
		var times []time.Duration
		_, err := runBatched(t.Context(), engine, agent.RunInput{}, func(s string) error {
			batches = append(batches, s)
			times = append(times, time.Since(start))
			return nil
		}, nil)
		if !errors.Is(err, agent.ErrStream) || !reflect.DeepEqual(batches, []string{"甲乙丙", "丁"}) ||
			!reflect.DeepEqual(times, []time.Duration{100 * time.Millisecond, 153 * time.Millisecond}) {
			t.Fatalf("flush: %q at %v, %v", batches, times, err)
		}
	})
}

func TestBatchWriteErrorCancelsProducer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := scriptedEngine(func(ctx context.Context, emit func(string) error) error {
			if err := emit("pending"); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		})
		_, err := runBatched(t.Context(), engine, agent.RunInput{}, func(string) error { return errors.New("disk full") }, nil)
		if !errors.Is(err, agent.ErrSave) {
			t.Fatalf("save error: %v", err)
		}
	})
}
