package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLISmokeScenario(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	t.Logf("CLI smoke test state path: %s", statePath)

	var out bytes.Buffer
	t.Log("Initializing blockchain state")
	if err := run([]string{"init", "-state", statePath, "-faucet", "100"}, &out); err != nil {
		t.Fatalf("init error: %v", err)
	}
	t.Logf("init output: %s", strings.TrimSpace(out.String()))

	aliceID := createAccountCLI(t, statePath, "alice")
	bobID := createAccountCLI(t, statePath, "bob")
	t.Logf("Created accounts: alice=%s bob=%s", aliceID, bobID)

	out.Reset()
	t.Log("Granting faucet coins to alice")
	if err := run([]string{"faucet", "-state", statePath, "-account", aliceID}, &out); err != nil {
		t.Fatalf("faucet error: %v", err)
	}
	t.Logf("faucet output: %s", strings.TrimSpace(out.String()))

	out.Reset()
	t.Log("Creating transfer transaction alice -> bob amount=25")
	if err := run([]string{"tx", "transfer", "-state", statePath, "-from", aliceID, "-to", bobID, "-amount", "25", "-key-index", "0"}, &out); err != nil {
		t.Fatalf("tx transfer error: %v", err)
	}
	t.Logf("transfer output: %s", strings.TrimSpace(out.String()))

	out.Reset()
	t.Log("Adding a block from pending transactions")
	if err := run([]string{"block", "add", "-state", statePath, "-limit", "100"}, &out); err != nil {
		t.Fatalf("block add error: %v", err)
	}
	t.Logf("block add output: %s", strings.TrimSpace(out.String()))

	out.Reset()
	t.Log("Reading balances after block commit")
	if err := run([]string{"show", "balances", "-state", statePath}, &out); err != nil {
		t.Fatalf("show balances error: %v", err)
	}
	output := out.String()
	t.Logf("balances output:\n%s", strings.TrimSpace(output))
	if !strings.Contains(output, "BALANCE "+aliceID+" alice 75") {
		t.Fatalf("unexpected balances output: %s", output)
	}
	if !strings.Contains(output, "BALANCE "+bobID+" bob 25") {
		t.Fatalf("unexpected balances output: %s", output)
	}

	out.Reset()
	t.Log("Validating full chain")
	if err := run([]string{"validate", "chain", "-state", statePath}, &out); err != nil {
		t.Fatalf("validate chain error: %v", err)
	}
	t.Logf("validate output: %s", strings.TrimSpace(out.String()))
	if strings.TrimSpace(out.String()) != "OK" {
		t.Fatalf("validate output = %q, want OK", strings.TrimSpace(out.String()))
	}
}

func TestStatePersistsBetweenRuns(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	t.Logf("Persistence test state path: %s", statePath)

	var out bytes.Buffer
	t.Log("Initializing blockchain state with faucet=55")
	if err := run([]string{"init", "-state", statePath, "-faucet", "55"}, &out); err != nil {
		t.Fatalf("init error: %v", err)
	}
	t.Logf("init output: %s", strings.TrimSpace(out.String()))

	accountID := createAccountCLI(t, statePath, "alice")
	t.Logf("Created account for persistence test: %s", accountID)

	out.Reset()
	t.Log("Granting faucet coins in one run")
	if err := run([]string{"faucet", "-state", statePath, "-account", accountID}, &out); err != nil {
		t.Fatalf("faucet error: %v", err)
	}
	t.Logf("faucet output: %s", strings.TrimSpace(out.String()))

	out.Reset()
	t.Log("Loading balances in a separate run")
	if err := run([]string{"show", "balances", "-state", statePath}, &out); err != nil {
		t.Fatalf("show balances error: %v", err)
	}
	t.Logf("balances output:\n%s", strings.TrimSpace(out.String()))

	if !strings.Contains(out.String(), "BALANCE "+accountID+" alice 55") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func createAccountCLI(t *testing.T, statePath, label string) string {
	t.Helper()

	var out bytes.Buffer
	t.Logf("Creating account with label=%s", label)
	if err := run([]string{"account", "create", "-state", statePath, "-label", label}, &out); err != nil {
		t.Fatalf("account create error: %v", err)
	}
	t.Logf("account create output: %s", strings.TrimSpace(out.String()))

	parts := strings.Fields(strings.TrimSpace(out.String()))
	if len(parts) < 3 || parts[0] != "ACCOUNT" {
		t.Fatalf("unexpected account create output: %q", out.String())
	}

	return parts[1]
}
