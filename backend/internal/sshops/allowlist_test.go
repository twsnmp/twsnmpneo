package sshops

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAllowlistLoadAndValidate(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, AllowedCommandsFileName)
	content := `
# Comment line
show clock
cat /etc/passwd; rm -rf /
echo $(whoami)
uname -a | grep Linux
systemctl reload nginx
`
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}

	builtin, custom, combined, gotPath := LoadAllowedCommands(dir)
	if gotPath != filePath {
		t.Fatalf("expected path %s, got %s", filePath, gotPath)
	}
	if len(builtin) == 0 {
		t.Fatalf("expected builtin commands")
	}
	// Only "show clock" and "systemctl reload nginx" should survive metacharacter filtering
	if len(custom) != 2 || custom[0] != "show clock" || custom[1] != "systemctl reload nginx" {
		t.Fatalf("unexpected custom commands: %v", custom)
	}
	if len(combined) != len(builtin)+2 {
		t.Fatalf("unexpected combined count: %d", len(combined))
	}

	if err := ValidateAllowedCommand(dir, "show running-config"); err != nil {
		t.Fatalf("expected builtin command allowed: %v", err)
	}
	if err := ValidateAllowedCommand(dir, "systemctl reload nginx"); err != nil {
		t.Fatalf("expected custom command allowed: %v", err)
	}
	if err := ValidateAllowedCommand(dir, "rm -rf /"); err == nil {
		t.Fatalf("expected arbitrary command to be rejected")
	}
	if err := ValidateAllowedCommand(dir, "show version; id"); err == nil {
		t.Fatalf("expected command with metacharacter to be rejected")
	}
}
