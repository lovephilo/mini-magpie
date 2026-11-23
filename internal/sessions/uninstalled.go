package sessions

import (
	"fmt"
	"os"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/proc"
)

func piUnavailable() bool {
	if testing.Testing() {
		return false
	}
	_, err := proc.Look("pi")
	return err != nil
}

// HiddenStamp changes whenever the hidden list is written, for a poll's tag.
func HiddenStamp() string {
	fi, err := os.Stat(gatewayHiddenPath())
	if err != nil {
		return ""
	}
	return fmt.Sprint(fi.ModTime().UnixNano(), "/", fi.Size())
}
