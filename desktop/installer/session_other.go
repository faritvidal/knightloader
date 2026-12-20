//go:build !windows

package main

// runsAsSessionUser is true: the installer asks for no other account here.
var runsAsSessionUser = func() bool { return true }
