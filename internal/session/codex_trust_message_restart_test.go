package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"al.essio.dev/pkg/shellescape"
	"github.com/BurntSushi/toml"
)

// #3861: Codex asked "do you trust this folder?" in a session started with a
// message or restarted, because only Start marked the folder trusted. The fake
// codex copies the config.toml it is started with; the folder must be in it.
func TestIssue3861_CodexFolderTrustedOnMessageStartAndRestart(t *testing.T) {
	for how, start := range map[string]func(*Instance) error{
		"start with message": func(i *Instance) error { return i.StartWithMessage("inspect the repository") },
		"restart":            func(i *Instance) error { return i.Restart() },
	} {
		t.Run(how, func(t *testing.T) {
			skipIfNoTmuxBinary(t)
			home := withIsolatedHomeAndConfig(t, "")
			defer SetInstallKindForTest(InstallKindExisting)()
			project := t.TempDir()
			codexHome := filepath.Join(home, ".codex")
			t.Setenv("CODEX_HOME", codexHome)
			config := GetCodexConfigPath(codexHome)
			writeTestFile(t, config, "model = \"gpt-test\"\n")

			atSpawn := filepath.Join(home, "config-at-spawn.toml")
			fakeCodex := filepath.Join(home, "bin", "codex")
			writeTestFile(t, fakeCodex, "#!/bin/sh\ncp "+shellescape.Quote(config)+" "+shellescape.Quote(atSpawn)+"\nexec sleep 60\n")
			if err := os.Chmod(fakeCodex, 0o700); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadUserConfig()
			if err != nil {
				t.Fatal(err)
			}
			cfg.Codex.Command = fakeCodex
			if err := SaveUserConfig(cfg); err != nil {
				t.Fatal(err)
			}

			title := uniqueShellTestTitle("Issue3861")
			inst := NewInstanceWithTool(title, project, "codex")
			inst.Command = "codex"
			t.Cleanup(codexDetections.Wait)
			t.Cleanup(func() { stopShellTestInstance(t, inst, title) })
			if err := start(inst); err != nil {
				t.Fatal(err)
			}

			var got struct {
				Projects map[string]struct {
					TrustLevel string `toml:"trust_level"`
				} `toml:"projects"`
			}
			if err := toml.Unmarshal([]byte(waitForFileContent(t, atSpawn, 10*time.Second)), &got); err != nil {
				t.Fatal(err)
			}
			if level := got.Projects[project].TrustLevel; level != "trusted" {
				t.Fatalf("trust_level of %s when codex started = %q, want \"trusted\"", project, level)
			}
		})
	}
}
