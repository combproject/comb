package scheduler

import "github.com/combproject/comb/internal/store"

// SpreadStrategy maximises distribution across nodes (minimise tasks per node).
// BinpackStrategy fills nodes to capacity before using the next one.
type Strategy uint8

const (
	SpreadStrategy  Strategy = iota
	BinpackStrategy Strategy = iota
)

// score returns a value in [0, 1] representing how desirable a node is for
// scheduling a new task.  Higher score → better candidate.
func score(node *store.NodeSpec, allTasks []*store.TaskPlacement, res store.Resources, strategy Strategy) float64 {
	taskCount := 0
	for _, t := range allTasks {
		if t.NodeID == node.ID &&
			(t.State == store.TaskStateRunning || t.State == store.TaskStateAssigned) {
			taskCount++
		}
	}

	// Base score: normalised inverse of task count (spread) or task count (binpack)
	var base float64
	switch strategy {
	case SpreadStrategy:
		base = 1.0 / float64(taskCount+1)
	case BinpackStrategy:
		base = float64(taskCount + 1)
	}

	// No resource info available — use base score only.
	return base
}
