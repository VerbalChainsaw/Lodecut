//go:build !windows

package main

import "os/exec"

const onWindows = false

func hideWindow(*exec.Cmd) {}

func shellIdle() (gone, known bool) { return pipelineEnded() }
