//go:build !windows

package main

import "os/exec"

func öffne(u string) { exec.Command("xdg-open", u).Start() }
