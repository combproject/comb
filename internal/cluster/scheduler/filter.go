package scheduler

import (
	"strings"

	"github.com/combproject/comb/internal/store"
)

// nodePassesConstraints returns true if the node satisfies all placement
// constraints expressed as "node.labels.KEY==VALUE" or "node.id==ID".
func nodePassesConstraints(node *store.NodeSpec, constraints []string) bool {
	for _, c := range constraints {
		if !evalConstraint(node, c) {
			return false
		}
	}
	return true
}

func evalConstraint(node *store.NodeSpec, expr string) bool {
	var key, op, val string
	if idx := strings.Index(expr, "=="); idx >= 0 {
		key, op, val = expr[:idx], "==", expr[idx+2:]
	} else if idx := strings.Index(expr, "!="); idx >= 0 {
		key, op, val = expr[:idx], "!=", expr[idx+2:]
	} else {
		return true // unparseable — skip
	}

	var nodeVal string
	switch key {
	case "node.id":
		nodeVal = node.ID
	case "node.hostname":
		nodeVal = node.Hostname
	default:
		if strings.HasPrefix(key, "node.labels.") {
			labelKey := strings.TrimPrefix(key, "node.labels.")
			nodeVal = node.Labels[labelKey]
		}
	}

	switch op {
	case "==":
		return nodeVal == val
	case "!=":
		return nodeVal != val
	}
	return true
}

// violatesAntiAffinity returns true if placing serviceID on nodeID would
// violate a "unique node per service" anti-affinity rule.
func violatesAntiAffinity(nodeID, serviceID string, tasks []*store.TaskPlacement) bool {
	for _, t := range tasks {
		if t.ServiceID == serviceID && t.NodeID == nodeID &&
			(t.State == store.TaskStateRunning || t.State == store.TaskStateAssigned || t.State == store.TaskStatePending) {
			return true
		}
	}
	return false
}
