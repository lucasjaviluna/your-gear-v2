package agent

import (
	"context"
	"sync/atomic"
)

// PreparedTool binds the exact operation to the preview shown for approval.
type PreparedTool struct {
	Preview string
	Run     func(context.Context) (string, error)
}

// Approval is a one-shot decision, scoped to a single pending call.
type Approval struct {
	Preview  string
	decision chan bool
	resolved atomic.Bool
}

func newApproval(preview string) *Approval {
	return &Approval{Preview: preview, decision: make(chan bool, 1)}
}

func (a *Approval) Resolve(allow bool) bool {
	if a == nil || a.decision == nil || !a.resolved.CompareAndSwap(false, true) {
		return false
	}
	a.decision <- allow
	return true
}
