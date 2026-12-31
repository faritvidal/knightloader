package main

import (
	"fmt"
	"testing"
)

func TestAnInstallLetsSignedInUsersStartTheUpdateTask(t *testing.T) {
	prev := allowSignedIn
	t.Cleanup(func() { allowSignedIn = prev })
	var opened []string
	allowSignedIn = func(task string) (bool, error) {
		opened = append(opened, task)
		return true, nil
	}

	openUpdateTask([]string{`C:\Users\jane\Downloads\knightloader-setup.exe`, "/S"})
	if fmt.Sprint(opened) != "[KnightLoader Update]" {
		t.Errorf("an install opened %v, want the update task", opened)
	}
	opened = nil
	openUpdateTask([]string{`C:\Program Files\KnightLoader\uninstall.exe`, "--uninstall"})
	if len(opened) > 0 {
		t.Errorf("an uninstall opened %v", opened)
	}
}
