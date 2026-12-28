package debrid

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllDebridsFileTreeIsWrittenOutToALimitedSize(t *testing.T) {
	name := strings.Repeat("a", 100_000)
	file := `{"n":"b","s":1}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"status":"success","data":{"magnets":[{"files":[{"n":%q,"e":[%s%s]}]}]}}`, name, strings.Repeat(file+",", 999), file)
	}))
	t.Cleanup(srv.Close)
	a := NewAllDebrid("k")
	a.base = srv.URL
	if files, err := a.magnetFiles(t.Context(), "1"); err == nil {
		t.Errorf("wrote out %d paths of %d characters each", len(files), len(name))
	}
}
