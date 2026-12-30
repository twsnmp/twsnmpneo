package sshops

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

const AllowedCommandsFileName = "ssh_allowed_commands.txt"

var ErrCommandNotAllowed = errors.New("ssh command is not in the allowlist")

// BuiltinAllowedCommands lists safe, read-only diagnostic and configuration inspection commands.
var BuiltinAllowedCommands = []string{
	"show running-config",
	"show version",
	"show interfaces",
	"show interfaces status",
	"show ip interface brief",
	"show ip route",
	"show vlan brief",
	"show cdp neighbors",
	"show cdp neighbors detail",
	"show lldp neighbors detail",
	"show mac address-table",
	"show ip arp",
	"show ip ospf neighbor",
	"show ip bgp summary",
	"show etherchannel summary",
	"show vrf",
	"show config",
	"show environment",
	"uci export",
	"lldpctl -f json",
	"ip -j neigh",
	"ip -j link",
	"ip -j route",
	"ip -j addr",
	"bridge -j fdb show",
	"/usr/bin/uptime",
	"uptime",
	"uname -a",
	"df -h",
	"free -m",
	"systemctl status",
}

// ContainsShellMeta reports whether cmd contains dangerous shell metacharacters or control characters.
func ContainsShellMeta(cmd string) bool {
	if cmd == "" {
		return false
	}
	for _, seq := range []string{";", "|", "&", "`", "$(", "${", ">", "<", "\n", "\r", "\x00"} {
		if strings.Contains(cmd, seq) {
			return true
		}
	}
	return false
}

// LoadAllowedCommands returns the built-in commands, validated custom commands from
// <dataDir>/ssh_allowed_commands.txt, the combined list, and the custom file path.
func LoadAllowedCommands(dataDir string) (builtin []string, custom []string, combined []string, filePath string) {
	builtin = append([]string(nil), BuiltinAllowedCommands...)
	seen := make(map[string]struct{}, len(builtin))
	for _, c := range builtin {
		seen[c] = struct{}{}
		combined = append(combined, c)
	}

	if dataDir == "" {
		return builtin, nil, combined, ""
	}
	filePath = filepath.Join(dataDir, AllowedCommandsFileName)
	f, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			// Create an empty commented template so admins know where to add custom commands
			_ = os.WriteFile(filePath, []byte("# Add 1 allowed SSH command per line (shell metacharacters like ; | & ` $() > < are rejected).\n"), 0644)
		}
		return builtin, nil, combined, filePath
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if ContainsShellMeta(line) {
			slog.Warn("Skipping unsafe SSH command in allowlist file (shell metacharacters detected)",
				"file", filePath, "line", lineNo, "command", line)
			continue
		}
		if _, exists := seen[line]; !exists {
			seen[line] = struct{}{}
			custom = append(custom, line)
			combined = append(combined, line)
		}
	}
	return builtin, custom, combined, filePath
}

// ValidateAllowedCommand checks that cmd exactly matches a command in the built-in
// or <dataDir>/ssh_allowed_commands.txt allowlist.
func ValidateAllowedCommand(dataDir, cmd string) error {
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "" {
		return fmt.Errorf("%w: empty command", ErrCommandNotAllowed)
	}
	if ContainsShellMeta(trimmed) {
		return fmt.Errorf("%w: shell metacharacters are forbidden", ErrCommandNotAllowed)
	}
	_, _, combined, _ := LoadAllowedCommands(dataDir)
	for _, allowed := range combined {
		if trimmed == allowed {
			return nil
		}
	}
	return fmt.Errorf("%w: %q", ErrCommandNotAllowed, trimmed)
}
