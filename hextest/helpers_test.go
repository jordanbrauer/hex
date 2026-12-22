package hextest_test

import (
	"fmt"
	"testing"
)

// captureTB records assertion failures and cleanups instead of failing the
// enclosing test, so helper diagnostics and cleanup behaviour can be checked
// directly.
type captureTB struct {
	testing.TB

	fatals   []string
	errors   []string
	cleanups []func()
}

func (c *captureTB) Helper() {}

func (c *captureTB) Cleanup(fn func()) {
	c.cleanups = append(c.cleanups, fn)
}

func (c *captureTB) Fatalf(format string, args ...any) {
	c.fatals = append(c.fatals, fmt.Sprintf(format, args...))
}

func (c *captureTB) Errorf(format string, args ...any) {
	c.errors = append(c.errors, fmt.Sprintf(format, args...))
}

func (c *captureTB) cleanup() {
	for i := len(c.cleanups) - 1; i >= 0; i-- {
		c.cleanups[i]()
	}
}

func (c *captureTB) fatalText() string {
	return joinMessages(c.fatals)
}

func (c *captureTB) errorText() string {
	return joinMessages(c.errors)
}

func joinMessages(messages []string) string {
	out := ""

	for i, message := range messages {
		if i > 0 {
			out += "\n"
		}

		out += message
	}

	return out
}
