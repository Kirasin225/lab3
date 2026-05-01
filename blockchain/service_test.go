package blockchain

import (
	"strings"
	"testing"
	"time"
)

func TestNewStateCreatesGenesisBlock(t *testing.T) {
	now := time.Date(2026, 4, 4, 10, 0, 0, 0, time.UTC)
	t.Logf("Creating a new state at %s", now.Format(time.RFC3339))
	state := NewState(100, now)

	if len(state.Blockchain.BlockHistory) != 1 {
		t.Fatalf("genesis blocks = %d, want 1", len(state.Blockchain.BlockHistory))
	}
	if state.Blockchain.BlockHistory[0].Index != 0 {
		t.Fatalf("genesis index = %d, want 0", state.Blockchain.BlockHistory[0].Index)
	}
}

func TestAccountIDIsStableAfterAddingKey(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating account alice")

	account, err := service.CreateAccount("alice")
	if err != nil {
		t.Fatalf("CreateAccount() error: %v", err)
	}
	originalID := account.ID
	t.Logf("Original account id: %s", originalID)

	t.Log("Adding a second key pair to the same account")
	if _, err := service.AddKeyPair(account.ID); err != nil {
		t.Fatalf("AddKeyPair() error: %v", err)
	}

	if service.State().Accounts[originalID].ID != originalID {
		t.Fatalf("account id changed after add-key")
	}
}

func TestTransactionAndBlockIDsAreDeterministic(t *testing.T) {
	t.Log("Building two identical transactions and blocks")
	operation := BuildOperation("alice", "bob", 10, 0, "op-nonce", "deadbeef")
	transactionOne := BuildTransaction([]Operation{operation}, "tx-nonce")
	transactionTwo := BuildTransaction([]Operation{operation}, "tx-nonce")
	if transactionOne.TransactionID != transactionTwo.TransactionID {
		t.Fatalf("transaction ids differ: %s != %s", transactionOne.TransactionID, transactionTwo.TransactionID)
	}

	now := time.Date(2026, 4, 4, 12, 0, 0, 0, time.UTC)
	blockOne := NewBlock(1, "prev", []Transaction{transactionOne}, nil, now)
	blockTwo := NewBlock(1, "prev", []Transaction{transactionOne}, nil, now)
	if blockOne.BlockID != blockTwo.BlockID {
		t.Fatalf("block ids differ: %s != %s", blockOne.BlockID, blockTwo.BlockID)
	}
}

func TestFaucetCreatesDedicatedBlock(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating account alice for faucet block test")
	alice, err := service.CreateAccount("alice")
	if err != nil {
		t.Fatalf("CreateAccount() error: %v", err)
	}

	t.Log("Granting faucet and expecting an immediate committed block")
	grant, err := service.GrantFaucet(alice.ID)
	if err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}

	if len(service.State().Blockchain.BlockHistory) != 2 {
		t.Fatalf("block history length = %d, want 2", len(service.State().Blockchain.BlockHistory))
	}
	if got := len(service.State().Blockchain.BlockHistory[1].FaucetGrants); got != 1 {
		t.Fatalf("faucet grants in block = %d, want 1", got)
	}
	if got := service.State().Blockchain.BlockHistory[1].FaucetGrants[0].GrantID; got != grant.GrantID {
		t.Fatalf("grant id in block = %s, want %s", got, grant.GrantID)
	}
	if got := service.State().Blockchain.CoinDatabase[alice.ID]; got != 100 {
		t.Fatalf("alice balance = %d, want 100", got)
	}
}

func TestTransferBlockFlowUpdatesBalances(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating alice and bob accounts")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")
	t.Logf("alice=%s bob=%s", alice.ID, bob.ID)

	t.Log("Granting faucet to alice")
	if _, err := service.GrantFaucet(alice.ID); err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}
	t.Log("Creating transfer transaction alice -> bob amount=25")
	if _, err := service.CreateTransferTransaction(alice.ID, bob.ID, 25, 0); err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}
	t.Log("Adding a block with pending transactions")
	if _, err := service.AddBlock(100); err != nil {
		t.Fatalf("AddBlock() error: %v", err)
	}

	t.Logf("Final balances: alice=%d bob=%d", service.State().Blockchain.CoinDatabase[alice.ID], service.State().Blockchain.CoinDatabase[bob.ID])
	if got := service.State().Blockchain.CoinDatabase[alice.ID]; got != 75 {
		t.Fatalf("alice balance = %d, want 75", got)
	}
	if got := service.State().Blockchain.CoinDatabase[bob.ID]; got != 25 {
		t.Fatalf("bob balance = %d, want 25", got)
	}
}

func TestTransferWithNonZeroKeyIndex(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating alice and bob accounts")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")

	t.Log("Adding an extra key pair for alice")
	if _, err := service.AddKeyPair(alice.ID); err != nil {
		t.Fatalf("AddKeyPair() error: %v", err)
	}
	t.Log("Granting faucet to alice")
	if _, err := service.GrantFaucet(alice.ID); err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}
	t.Log("Creating transfer signed with key index 1")
	if _, err := service.CreateTransferTransaction(alice.ID, bob.ID, 10, 1); err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}
}

func TestRejectsInvalidSignature(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating accounts for invalid signature test")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")
	if _, err := service.GrantFaucet(alice.ID); err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}

	transaction, err := service.CreateTransferTransaction(alice.ID, bob.ID, 10, 0)
	if err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}

	t.Log("Corrupting signature before block validation")
	transaction.Operations[0].SignatureHex = strings.Repeat("0", len(transaction.Operations[0].SignatureHex))
	transaction.Operations[0].OperationID = computeOperationID(transaction.Operations[0])
	transaction.TransactionID = computeTransactionID(transaction)
	block := NewBlock(service.lastBlock().Index+1, service.lastBlock().BlockID, []Transaction{transaction}, nil, service.now())

	if _, err := service.validateBlock(block); err == nil {
		t.Fatalf("expected validateBlock() error")
	}
}

func TestRejectsInsufficientBalance(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating accounts without faucet funding")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")

	if _, err := service.CreateTransferTransaction(alice.ID, bob.ID, 10, 0); err == nil {
		t.Fatalf("expected insufficient balance error")
	}
}

func TestRejectsDuplicateOperationAndTransaction(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating accounts for duplicate transaction test")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")
	if _, err := service.GrantFaucet(alice.ID); err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}

	transaction, err := service.CreateTransferTransaction(alice.ID, bob.ID, 10, 0)
	if err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}
	if _, err := service.AddBlock(100); err != nil {
		t.Fatalf("AddBlock() error: %v", err)
	}

	t.Log("Reusing the same transaction in a new block must fail")
	block := NewBlock(service.lastBlock().Index+1, service.lastBlock().BlockID, []Transaction{transaction}, nil, service.now())
	if _, err := service.validateBlock(block); err == nil {
		t.Fatalf("expected duplicate transaction error")
	}
}

func TestRejectsWrongPrevHash(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating accounts for wrong prevHash test")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")
	if _, err := service.GrantFaucet(alice.ID); err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}

	transaction, err := service.CreateTransferTransaction(alice.ID, bob.ID, 10, 0)
	if err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}

	block := NewBlock(service.lastBlock().Index+1, "wrong-prev-hash", []Transaction{transaction}, nil, service.now())
	if _, err := service.validateBlock(block); err == nil {
		t.Fatalf("expected prev hash error")
	}
}

func TestRejectsConflictingPendingTransactions(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating accounts for conflicting pending transactions test")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")
	charlie, _ := service.CreateAccount("charlie")
	if _, err := service.GrantFaucet(alice.ID); err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}

	if _, err := service.CreateTransferTransaction(alice.ID, bob.ID, 80, 0); err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}
	t.Log("Adding a second transfer that overspends the same balance snapshot")
	if _, err := service.CreateTransferTransaction(alice.ID, charlie.ID, 80, 0); err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}

	if _, err := service.AddBlock(100); err == nil {
		t.Fatalf("expected conflicting transactions error")
	}
}

func TestValidateChainDetectsTampering(t *testing.T) {
	service := newDeterministicService()
	t.Log("Creating a valid chain before tampering")
	alice, _ := service.CreateAccount("alice")
	bob, _ := service.CreateAccount("bob")
	if _, err := service.GrantFaucet(alice.ID); err != nil {
		t.Fatalf("GrantFaucet() error: %v", err)
	}
	if _, err := service.CreateTransferTransaction(alice.ID, bob.ID, 10, 0); err != nil {
		t.Fatalf("CreateTransferTransaction() error: %v", err)
	}
	if _, err := service.AddBlock(100); err != nil {
		t.Fatalf("AddBlock() error: %v", err)
	}
	if err := service.ValidateChain(); err != nil {
		t.Fatalf("ValidateChain() error: %v", err)
	}

	t.Log("Tampering with a confirmed operation amount")
	service.State().Blockchain.BlockHistory[len(service.State().Blockchain.BlockHistory)-1].Transactions[0].Operations[0].Amount = 999
	if err := service.ValidateChain(); err == nil {
		t.Fatalf("expected ValidateChain() error after tampering")
	}
}

func newDeterministicService() *Service {
	nowSeed := time.Date(2026, 4, 4, 12, 0, 0, 0, time.UTC)
	nowCalls := 0
	nonceCalls := 0

	return NewServiceWithDeps(
		NewState(100, nowSeed),
		func() time.Time {
			value := nowSeed.Add(time.Duration(nowCalls) * time.Second)
			nowCalls++
			return value
		},
		func() string {
			nonceCalls++
			return "nonce-" + string(rune('A'+nonceCalls-1))
		},
	)
}
