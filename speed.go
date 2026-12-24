package main

import (
	"context"
	"elevenbox/internal/model"
	"elevenbox/internal/speedtest"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"path/filepath"
	"sync"
)

type SpeedTestDoneEvent struct {
	TaskID    string `json:"taskId"`
	Kind      string `json:"kind"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
	Cancelled bool   `json:"cancelled"`
}
type SpeedTestState struct {
	SpeedTestDoneEvent
	Running bool `json:"running"`
}
type speedManager struct {
	sync.Mutex
	seq    uint64
	state  SpeedTestState
	cancel context.CancelFunc
}

func (a *App) emit(name string, payload any) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, name, payload)
	}
}
func (a *App) GetSpeedTestState() SpeedTestState {
	a.speed.Lock()
	defer a.speed.Unlock()
	return a.speed.state
}
func (a *App) CancelSpeedTest() {
	a.speed.Lock()
	defer a.speed.Unlock()
	if a.speed.cancel != nil {
		a.speed.cancel()
	}
}
func (a *App) runBatch(group, kind string, selectBest bool) ([]model.Node, error) {
	return a.runBatchWith(group, kind, selectBest, speedtest.RunBatch)
}

var errSpeedBusy = errors.New("ERR_SPEEDTEST_BUSY：已有测速任务正在进行")

type batchRunner func(context.Context, string, string, []model.Node, bool, func(model.Node)) error

func progressEvent(task SpeedTestState, n model.Node) map[string]any {
	event := map[string]any{"taskId": task.TaskID, "kind": task.Kind, "completed": task.Completed, "total": task.Total, "nodeId": n.ID, "latencyMs": n.LatencyMs}
	if task.Kind == "speed" {
		event["speedBps"] = n.SpeedBps
	}
	if n.LatencyMs < 0 || task.Kind == "speed" && n.SpeedBps < 0 {
		event["error"] = "节点不可达或测速失败"
	}
	return event
}

func (a *App) runBatchWith(group, kind string, selectBest bool, run batchRunner) ([]model.Node, error) {
	if !a.batchMu.TryLock() {
		return nil, errSpeedBusy
	}
	defer a.batchMu.Unlock()
	initial := a.store.GetState()
	nodes := filterNodesByGroup(initial.Nodes, group)
	m := &a.speed
	m.Lock()
	if len(nodes) == 0 {
		m.Unlock()
		return initial.Nodes, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.seq++
	m.state = SpeedTestState{SpeedTestDoneEvent{TaskID: fmt.Sprint(m.seq), Kind: kind, Total: len(nodes)}, true}
	m.cancel = cancel
	m.Unlock()

	completed := make(map[string]model.Node)
	path, _ := a.runner.ResolveCorePath(initial.Settings.CorePath)
	err := run(ctx, path, filepath.Join(a.store.BaseDir(), "tmp"), nodes, kind == "speed", func(n model.Node) {
		m.Lock()
		defer m.Unlock()
		completed[n.ID] = n
		m.state.Completed++
		a.emit("speedtest:progress", progressEvent(m.state, n))
	})
	m.Lock()
	cancelled := ctx.Err() != nil
	m.cancel = nil
	m.Unlock()
	if cancelled {
		err = nil
	}
	if len(completed) > 0 {
		err = a.store.Update(func(s *model.AppState) {
			for i := range s.Nodes {
				n := &s.Nodes[i]
				if result, ok := completed[n.ID]; ok {
					effective := s.EffectiveNode(*n)
					if result.Server != effective.Server || result.Port != effective.Port || result.SubscriptionID != n.SubscriptionID {
						continue
					}
					n.LatencyMs = result.LatencyMs
					if kind == "speed" {
						n.SpeedBps = result.SpeedBps
					}
				}
			}
		})
	}
	m.Lock()
	m.state.Cancelled = cancelled
	m.state.Running = false
	done := m.state.SpeedTestDoneEvent
	m.Unlock()
	a.emit("speedtest:done", done)
	if cancelled && selectBest && err == nil {
		err = errors.New("测速已取消，未切换节点")
	}
	return a.store.GetState().Nodes, err
}
