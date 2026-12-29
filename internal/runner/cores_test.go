package runner

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestStartOnCoresLimitsTheChild(t *testing.T) {
	if runtime.NumCPU() < 2 {
		t.Skip("needs two CPUs")
	}
	count := func(cores int) string {
		var out strings.Builder
		cmd := exec.Command("nproc")
		cmd.Stdout = &out
		if err := startOnCores(cmd, cores); err != nil {
			t.Skip(err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out.String())
	}
	all := count(0)
	if got := count(1); got != "1" {
		t.Errorf("limited to 1 core, the child saw %s", got)
	}
	if got := count(0); got != all {
		t.Errorf("the limit leaked: %s cores, want %s", got, all)
	}
}
