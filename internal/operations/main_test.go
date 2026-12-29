package operations_test

import (
	"fmt"
	"os"
	"testing"

	"gridfm/internal/testenv"
)

func TestMain(m *testing.M) {
	cleanup, err := testenv.IsolateUserDirs()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}
