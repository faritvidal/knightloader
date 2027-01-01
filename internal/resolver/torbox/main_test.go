package torbox

import (
	"os"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

func TestMain(m *testing.M) {
	httpx.LocalServices.Store(true)
	os.Exit(m.Run())
}
