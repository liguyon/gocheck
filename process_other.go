//go:build !unix

package main

import (
	"context"
	"os/exec"
)

func stageCommand(ctx context.Context, args []string) *exec.Cmd {
	return exec.CommandContext(ctx, args[0], args[1:]...)
}
