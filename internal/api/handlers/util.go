package handlers

import "fmt"

// errorf builds a formatted error for handler responses.
func errorf(format string, args ...interface{}) error {
	return fmt.Errorf(format, args...)
}
