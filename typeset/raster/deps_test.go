package raster

import (
	"os/exec"
	"strings"
	"testing"
)

// The raster package is what every renderer imports, so it takes only
// the standard library: the table language, the line breaker and
// Unicode's tables belong to the programs that make boards.
func TestRasterStaysLight(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Skipf("go list unavailable: %v", err)
	}
	if got := strings.Fields(string(out)); len(got) != 1 {
		t.Errorf("raster depends on %s", got)
	}
}
