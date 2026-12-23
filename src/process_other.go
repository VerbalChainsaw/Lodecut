//go:build !windows

package main

import "os/exec"

const onWindows = false

func hideWindow(*exec.Cmd) {}

func nativeProcesses() []processRow { return nil }

func shellIdle() (gone, known bool) { return pipelineEnded() }
