package provider

import (
	"os"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.RunIn(m, func(home string) {
		testenv.Offline()
		CodexZstdForTests(false)
		devicePollFloor = 10 * time.Millisecond
	}))
}
