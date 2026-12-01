package cli

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func getBinaryName() string {
	if runtime.GOOS == "windows" {
		return "beancount-test.exe"
	}
	return "beancount-test"
}

func cleanupBinary(name string) {
	_ = os.Remove(name)
}

// TestStdinIntegration tests the full stdin functionality by running the compiled binary
func TestStdinIntegration(t *testing.T) {
	t.Run("CheckStdinSuccess", func(t *testing.T) {
		binaryName := getBinaryName()
		cmd := exec.Command("go", "build", "-o", binaryName, "../cmd/beancount")
		err := cmd.Run()
		assert.NoError(t, err)
		defer cleanupBinary(binaryName)

		checkCmd := exec.Command("./"+binaryName, "check", "-")
		checkCmd.Stdin = strings.NewReader("2024-01-01 open Assets:Checking USD")
		output, err := checkCmd.CombinedOutput()
		assert.NoError(t, err)
		assert.Contains(t, string(output), "✓ Check passed")
	})

	t.Run("CheckStdinDefault", func(t *testing.T) {
		binaryName := getBinaryName()
		cmd := exec.Command("go", "build", "-o", binaryName, "../cmd/beancount")
		err := cmd.Run()
		assert.NoError(t, err)
		defer cleanupBinary(binaryName)

		checkCmd := exec.Command("./"+binaryName, "check")
		checkCmd.Stdin = strings.NewReader("2024-01-01 open Assets:Checking USD")
		output, err := checkCmd.CombinedOutput()
		assert.NoError(t, err)
		assert.Contains(t, string(output), "✓ Check passed")
	})

	t.Run("FormatStdin", func(t *testing.T) {
		binaryName := getBinaryName()
		cmd := exec.Command("go", "build", "-o", binaryName, "../cmd/beancount")
		err := cmd.Run()
		assert.NoError(t, err)
		defer cleanupBinary(binaryName)

		formatCmd := exec.Command("./"+binaryName, "format", "-")
		formatCmd.Stdin = strings.NewReader("2024-01-01 open Assets:Checking USD")
		output, err := formatCmd.Output()
		assert.NoError(t, err)
		assert.Equal(t, "2024-01-01 open Assets:Checking USD\n", string(output))
	})

	t.Run("FormatStdinDefault", func(t *testing.T) {
		binaryName := getBinaryName()
		cmd := exec.Command("go", "build", "-o", binaryName, "../cmd/beancount")
		err := cmd.Run()
		assert.NoError(t, err)
		defer cleanupBinary(binaryName)

		formatCmd := exec.Command("./"+binaryName, "format")
		formatCmd.Stdin = strings.NewReader("2024-01-01 open Assets:Checking USD")
		output, err := formatCmd.Output()
		assert.NoError(t, err)
		assert.Equal(t, "2024-01-01 open Assets:Checking USD\n", string(output))
	})

	t.Run("CheckStdinError", func(t *testing.T) {
		binaryName := getBinaryName()
		cmd := exec.Command("go", "build", "-o", binaryName, "../cmd/beancount")
		assert.NoError(t, cmd.Run())
		defer cleanupBinary(binaryName)

		checkCmd := exec.Command("./"+binaryName, "check", "-")
		checkCmd.Stdin = strings.NewReader("2024-01-01 invalid directive")
		output, err := checkCmd.CombinedOutput()
		assert.Error(t, err)
		// Reported like a file's syntax error, in its source context.
		assert.Contains(t, string(output), "/dev/stdin:1:12: invalid token")
	})
}
