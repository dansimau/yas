package shellhook_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dansimau/yas/pkg/shellhook"
	"gotest.tools/v3/assert"
)

// TestScript_SourcesCommandsAndKeepsExitCode runs the hook in real shells
// around a fake command that asks for a directory change and exits with a
// given code.
func TestScript_SourcesCommandsAndKeepsExitCode(t *testing.T) {
	t.Parallel()

	hook := shellhook.Hook{Command: "fakecmd", EnvVar: "FAKECMD_SHELL_EXEC"}

	for _, shell := range []string{"bash", "zsh"} {
		for _, exitCode := range []string{"0", "3"} {
			// With "set -e" a failing command ends the shell, but not before
			// the hook has sourced the commands.
			for _, prelude := range []string{"", "set -e\n"} {
				name := shell + "/exit" + exitCode
				if prelude != "" {
					name += "/errexit"
				}

				t.Run(name, func(t *testing.T) {
					t.Parallel()

					if _, err := exec.LookPath(shell); err != nil {
						t.Skip(shell + " not installed")
					}

					binDir := t.TempDir()

					targetDir, err := filepath.EvalSymlinks(t.TempDir())
					assert.NilError(t, err)

					// The fake command asks for a directory change and for the
					// resulting directory to be printed.
					fake := "#!/bin/sh\nprintf \"cd '%s'\\npwd -P\\n\" \"$1\" >> \"$FAKECMD_SHELL_EXEC\"\nexit $2\n"
					assert.NilError(t, os.WriteFile(filepath.Join(binDir, "fakecmd"), []byte(fake), 0o755))

					script := prelude + hook.Script(shell) + "\n" +
						"fakecmd \"$TARGET_DIR\" " + exitCode + "\n" +
						"echo \"exit=$? env=${FAKECMD_SHELL_EXEC:-unset}\"\n"

					cmd := exec.Command(shell, "-c", script)

					cmd.Env = append(os.Environ(),
						"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
						"TARGET_DIR="+targetDir,
					)

					out, err := cmd.CombinedOutput()

					if prelude != "" && exitCode != "0" {
						// The shell ends at the failing call, after the hook
						// has sourced the commands.
						var exitErr *exec.ExitError

						assert.Assert(t, errors.As(err, &exitErr), string(out))
						assert.Equal(t, strconv.Itoa(exitErr.ExitCode()), exitCode)
						assert.Equal(t, strings.TrimSpace(string(out)), targetDir)

						return
					}

					assert.NilError(t, err, string(out))
					assert.Equal(t, strings.TrimSpace(string(out)), targetDir+"\nexit="+exitCode+" env=unset")
				})
			}
		}
	}
}
