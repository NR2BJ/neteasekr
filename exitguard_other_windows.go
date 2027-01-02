//go:build !amd64

package main

import "os"

func (*exitGuard) attach(*os.Process) bool { return false }
