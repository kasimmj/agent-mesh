// Package orchestrator runs workflows by dispatching agent tasks over NATS.
package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/kasimmj/agent-mesh/control-plane/internal/registry"
	"github.com/kasimmj/agent-mesh/control-plane/internal/workflow"
)

const (
	heartbeatSubject = "agent.heartbeat"
	taskSubjectTpl   = "agent.task.%s"
	resultSubject    = "agent.result"
)

// Orchestrator is the central engine that runs workflows.
type Orchestrator struct {
	nc       *nats.Conn
	reg      *registry.Registry
	logger   *slog.Logger
	running  sync.Map // workflowID -> *runState
	stopChan chan struct{}
}

type runState struct {
	wf       *workflow.Workflow
	results  sync.Map // stepID -> step result
	finished chan struct{}
	err      error
}

// New creates an orchestrator connected to NATS.
func New(natsURL string, reg *registry.Registry, logger *slog.Logger) (*Orchestrator, error) {
	nc, err := nats.Connect(natsURL,
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
		nats.Timeout(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("connecting to nats: %w", err)
	}
	return &Orchestrator{
		nc:       nc,
		reg:      reg,
		logger:   logger,
		stopChan: make(chan struct{}),
	}, nil
}

// Start begins listening for heartbeats and results.
func (o *Orchestrator) Start(ctx context.Context) error {
	if _, err := o.nc.Subscribe(heartbeatSubject, o.handleHeartbeat); err != nil {
		return fmt.Errorf("subscribing to heartbeats: %w", err)
	}
	if _, err := o.nc.Subscribe(resultSubject, o.handleResult); err != nil {
		return fmt.Errorf("subscribing to results: %w", err)
	}

	go o.pruneLoop(ctx)
	o.logger.Info("orchestrator started")
	return nil
}

// Close terminates the orchestrator.
func (o *Orchestrator) Close() {
	close(o.stopChan)
	if o.nc != nil {
		o.nc.Close()
	}
}

// Submit kicks off a workflow run, returning the run ID.
func (o *Orchestrator) Submit(ctx context.Context, wf *workflow.Workflow, input map[string]any) (string, error) {
	if err := wf.Validate(); err != nil {
		return "", err
	}
	runID := workflow.NewRunID()
	st := &runState{wf: wf, finished: make(chan struct{})}
	o.running.Store(runID, st)

	go o.executeWorkflow(ctx, runID, st, input)
	return runID, nil
}

// Wait blocks until the workflow completes and returns its result.
func (o *Orchestrator) Wait(runID string) (any, error) {
	v, ok := o.running.Load(runID)
	if !ok {
		return nil, errors.New("unknown run id")
	}
	st := v.(*runState)
	<-st.finished
	if st.err != nil {
		return nil, st.err
	}
	// Final step output is the workflow output.
	last := st.wf.Steps[len(st.wf.Steps)-1]
	v2, _ := st.results.Load(last.ID)
	return v2, nil
}

func (o *Orchestrator) executeWorkflow(ctx context.Context, runID string, st *runState, input map[string]any) {
	defer close(st.finished)
	for _, step := range st.wf.Steps {
		if err := o.runStep(ctx, runID, st, step, input); err != nil {
			st.err = fmt.Errorf("step %s: %w", step.ID, err)
			o.logger.Error("step failed", "run", runID, "step", step.ID, "err", err)
			return
		}
	}
}

func (o *Orchestrator) runStep(ctx context.Context, runID string, st *runState, step workflow.Step, input map[string]any) error {
	subject := fmt.Sprintf(taskSubjectTpl, step.Agent)
	payload, err := json.Marshal(map[string]any{
		"run_id":  runID,
		"step_id": step.ID,
		"input":   step.Input,
	})
	if err != nil {
		return err
	}

	timeout := step.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}

	msg, err := o.nc.RequestWithContext(ctxOrTimeout(ctx, timeout), subject, payload)
	if err != nil {
		return fmt.Errorf("requesting %s: %w", step.Agent, err)
	}

	var result map[string]any
	if err := json.Unmarshal(msg.Data, &result); err != nil {
		return fmt.Errorf("decoding result: %w", err)
	}
	st.results.Store(step.ID, result["output"])
	return nil
}

func (o *Orchestrator) handleHeartbeat(msg *nats.Msg) {
	var info registry.AgentInfo
	if err := json.Unmarshal(msg.Data, &info); err != nil {
		o.logger.Warn("bad heartbeat", "err", err)
		return
	}
	o.reg.Heartbeat(info)
}

func (o *Orchestrator) handleResult(_ *nats.Msg) {
	// Reserved for future async result correlation
}

func (o *Orchestrator) pruneLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-o.stopChan:
			return
		case <-t.C:
			n := o.reg.PruneStale(90 * time.Second)
			if n > 0 {
				o.logger.Info("pruned stale agents", "count", n)
			}
		}
	}
}

func ctxOrTimeout(ctx context.Context, timeout time.Duration) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	c, _ := context.WithTimeout(ctx, timeout)
	return c
}
