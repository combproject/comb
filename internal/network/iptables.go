package network

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

// iptablesBin is resolved once; falls back to bare name (PATH lookup).
var iptablesBin = func() string {
	if p, err := exec.LookPath("iptables"); err == nil {
		return p
	}
	return "iptables"
}()

// ensureRule appends a rule to table/chain only if an identical rule does not
// already exist (idempotent), using iptables -C then -A.
func ensureRule(table, chain string, rule ...string) error {
	if runIPT(append([]string{"-t", table, "-C", chain}, rule...)) == nil {
		return nil
	}
	return runIPT(append([]string{"-t", table, "-A", chain}, rule...))
}

// deleteRule removes a rule if present, ignoring "not found" errors.
func deleteRule(table, chain string, rule ...string) {
	_ = runIPT(append([]string{"-t", table, "-D", chain}, rule...))
}

func runIPT(args []string) error {
	cmd := exec.Command(iptablesBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return nil
}

// parsePortProto parses a Docker port key like "80/tcp" into (80, "tcp").
func parsePortProto(s string) (int, string) {
	proto := "tcp"
	port := s
	if i := strings.IndexByte(s, '/'); i >= 0 {
		port = s[:i]
		if p := s[i+1:]; p != "" {
			proto = p
		}
	}
	return atoi(port), proto
}

func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

// isExists reports whether err indicates an "already exists" condition from
// netlink, which we treat as success for idempotent setup.
func isExists(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "exists")
}
