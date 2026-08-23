package tests

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestBuildAndSelfCheck(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	commands := [][]string{
		{`go`, `build`, `./...`},
		{`go`, `run`, `./cmd/circuitbreaker`, `--self-check`},
	}
	for _, args := range commands {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = `..`
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf(`command %v failed: %v
%s`, args, err, out)
		}
	}
}
