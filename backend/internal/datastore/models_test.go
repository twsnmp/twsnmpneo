package datastore

import (
	"encoding/json"
	"testing"
)

func TestNotifyConfUnmarshalLegacyFields(t *testing.T) {
	var conf NotifyConfEnt
	err := json.Unmarshal([]byte(`{
		"MailUser":"legacy-user",
		"MailPassword":"legacy-password",
		"WebhookURL":"https://legacy.example/hook"
	}`), &conf)
	if err != nil {
		t.Fatalf("unmarshal legacy notify config: %v", err)
	}
	if conf.User != "legacy-user" || conf.Password != "legacy-password" ||
		conf.WebHookNotify != "https://legacy.example/hook" {
		t.Fatalf("legacy fields were not migrated: %+v", conf)
	}
}

func TestNotifyConfUnmarshalPrefersCurrentFields(t *testing.T) {
	var conf NotifyConfEnt
	err := json.Unmarshal([]byte(`{
		"User":"current-user",
		"MailUser":"legacy-user",
		"WebHookNotify":"https://current.example/hook",
		"WebhookURL":"https://legacy.example/hook"
	}`), &conf)
	if err != nil {
		t.Fatalf("unmarshal notify config: %v", err)
	}
	if conf.User != "current-user" || conf.WebHookNotify != "https://current.example/hook" {
		t.Fatalf("current fields should take precedence: %+v", conf)
	}
}

func TestWAFConfigExcludedPathsValidation(t *testing.T) {
	cfg := DefaultWAFConf()
	cfg.ExcludedPaths = []string{"healthz", "/api/public"}
	if err := NormalizeWAFConf(&cfg); err != nil {
		t.Fatalf("expected valid ExcludedPaths to succeed, got: %v", err)
	}
	if len(cfg.ExcludedPaths) != 2 || cfg.ExcludedPaths[0] != "/healthz" || cfg.ExcludedPaths[1] != "/api/public" {
		t.Fatalf("unexpected normalized ExcludedPaths: %v", cfg.ExcludedPaths)
	}

	for _, bad := range []string{"//evil.com", `/\evil.com`} {
		badCfg := DefaultWAFConf()
		badCfg.ExcludedPaths = []string{bad}
		if err := NormalizeWAFConf(&badCfg); err == nil {
			t.Fatalf("expected error for invalid ExcludedPaths entry %q, got nil", bad)
		}
	}
}

func TestNodeAndNetworkAuthMigrationAndHelpers(t *testing.T) {
	// Legacy SNMPv3 + SSH node
	n := &NodeEnt{
		ID:       "n1",
		SnmpMode: "v3authpriv",
		User:     "legacy-user",
		Password: "legacy-password",
		SSHUser:  "ops",
	}
	if got := n.EffectiveSnmpUser(); got != "legacy-user" {
		t.Fatalf("expected fallback SNMP user legacy-user, got %q", got)
	}
	if got := n.EffectiveSnmpPassword(); got != "legacy-password" {
		t.Fatalf("expected fallback SNMP password legacy-password, got %q", got)
	}

	if !MigrateNodeAuth(n) {
		t.Fatalf("expected MigrateNodeAuth to report changes")
	}
	if n.SnmpUser != "legacy-user" || n.SnmpPassword != "legacy-password" {
		t.Fatalf("SNMPv3 migration failed: %+v", n)
	}
	if n.SSHAuthMode != "custom" || n.SSHPassword != "legacy-password" {
		t.Fatalf("SSH migration failed: %+v", n)
	}
	// General User/Password must be preserved for EST/SCEP/TWSNMP
	if n.User != "legacy-user" || n.Password != "legacy-password" {
		t.Fatalf("expected general User/Password to remain preserved, got %q / %q", n.User, n.Password)
	}
	// Idempotency
	if MigrateNodeAuth(n) {
		t.Fatalf("expected second MigrateNodeAuth call to be idempotent")
	}

	// Dedicated SnmpUser takes precedence and does not fall back to general Password
	n.SnmpUser = "snmp-only"
	n.SnmpPassword = "snmp-secret"
	if n.EffectiveSnmpUser() != "snmp-only" || n.EffectiveSnmpPassword() != "snmp-secret" {
		t.Fatalf("dedicated SNMP credentials not preferred: %q / %q", n.EffectiveSnmpUser(), n.EffectiveSnmpPassword())
	}

	// Profile SSH node migration
	nProf := &NodeEnt{ID: "n2", CredentialID: "cred-1"}
	if !MigrateNodeAuth(nProf) || nProf.SSHAuthMode != "profile" {
		t.Fatalf("expected profile SSH migration, got %+v", nProf)
	}

	// NetworkEnt snake_case unmarshal + migration
	var nw NetworkEnt
	err := json.Unmarshal([]byte(`{
		"ID":"nw1",
		"snmp_mode":"v3sha256aes128",
		"User":"nw-legacy",
		"Password":"nw-pass",
		"ssh_auth_mode":"profile",
		"credential_id":"cred-1",
		"gnmi_port":"57400",
		"gnmi_user":"gnmi-u",
		"gnmi_password":"gnmi-p"
	}`), &nw)
	if err != nil {
		t.Fatalf("unmarshal NetworkEnt: %v", err)
	}
	if nw.SSHAuthMode != "profile" || nw.CredentialID != "cred-1" || nw.GNMIUser != "gnmi-u" || nw.GNMIPassword != "gnmi-p" {
		t.Fatalf("NetworkEnt SSH/gNMI fields not unmarshaled: %+v", nw)
	}
	if !MigrateNetworkAuth(&nw) {
		t.Fatalf("expected MigrateNetworkAuth to migrate legacy SNMPv3")
	}
	if nw.SnmpUser != "nw-legacy" || nw.SnmpPassword != "nw-pass" {
		t.Fatalf("NetworkEnt SNMPv3 migration failed: %+v", nw)
	}
	if MigrateNetworkAuth(&nw) {
		t.Fatalf("expected MigrateNetworkAuth to be idempotent")
	}
}
