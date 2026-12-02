package htmlcmd

import (
	"os"
	"testing"
)

const selfCLIEnv = "ASAGAO_HTMLCMD_TEST_RUN_CLI"

// TestMain lets the test binary double as the CLI: tests that exec the
// executable returned by selfCLI run Run with the given arguments, so no
// separate main package is needed.
func TestMain(m *testing.M) {
	if os.Getenv(selfCLIEnv) == "1" {
		os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// selfCLI returns the path of an executable that runs the CLI. Child processes
// inherit the environment variable set here.
func selfCLI(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(selfCLIEnv, "1")
	return exe
}
