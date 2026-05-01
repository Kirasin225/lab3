package blockchain

import (
	"fmt"
	"sort"
	"time"

	"github.com/pkg/errors"

	"lab3_blockchain/signature"
)

type Service struct {
	state    *State
	now      func() time.Time
	newNonce func() string
}

func NewService(state *State) *Service {
	return NewServiceWithDeps(state, time.Now, func() string {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	})
}

func NewServiceWithDeps(state *State, now func() time.Time, newNonce func() string) *Service {
	state.Normalize()

	return &Service{
		state:    state,
		now:      now,
		newNonce: newNonce,
	}
}

func (s *Service) State() *State {
	return s.state
}

func (s *Service) CreateAccount(label string) (Account, error) {
	keyPair, err := generateKeyPair(defaultAccountKeyBits)
	if err != nil {
		return Account{}, errors.Wrap(err, "generate first key pair")
	}

	accountID := computeAccountID(keyPair)
	if _, exists := s.state.Accounts[accountID]; exists {
		return Account{}, errors.Errorf("account already exists: %s", accountID)
	}

	account := Account{
		ID:     accountID,
		Label:  label,
		Wallet: []KeyPair{keyPair},
	}
	s.state.Accounts[accountID] = account
	s.state.Blockchain.CoinDatabase[accountID] = s.state.Blockchain.CoinDatabase[accountID]
	return account, nil
}

func (s *Service) AddKeyPair(accountID string) (KeyPair, error) {
	account, ok := s.state.Accounts[accountID]
	if !ok {
		return KeyPair{}, errors.Errorf("account not found: %s", accountID)
	}

	keyPair, err := generateKeyPair(defaultAccountKeyBits)
	if err != nil {
		return KeyPair{}, errors.Wrap(err, "generate additional key pair")
	}

	account.Wallet = append(account.Wallet, keyPair)
	s.state.Accounts[accountID] = account
	return keyPair, nil
}

func (s *Service) GrantFaucet(accountID string) (FaucetGrant, error) {
	if _, ok := s.state.Accounts[accountID]; !ok {
		return FaucetGrant{}, errors.Errorf("account not found: %s", accountID)
	}

	grant := NewFaucetGrant(accountID, s.state.Blockchain.FaucetCoins, s.now())
	lastBlock := s.lastBlock()
	block := NewBlock(lastBlock.Index+1, lastBlock.BlockID, nil, []FaucetGrant{grant}, s.now())

	result, err := s.validateBlock(block)
	if err != nil {
		return FaucetGrant{}, errors.Wrap(err, "validate faucet block")
	}

	s.state.Blockchain.BlockHistory = append(s.state.Blockchain.BlockHistory, block)
	s.state.Blockchain.CoinDatabase = result.balances
	return grant, nil
}

func (s *Service) CreateTransferTransaction(fromID, toID string, amount, keyIndex int) (Transaction, error) {
	fromAccount, ok := s.state.Accounts[fromID]
	if !ok {
		return Transaction{}, errors.Errorf("sender account not found: %s", fromID)
	}
	if _, ok := s.state.Accounts[toID]; !ok {
		return Transaction{}, errors.Errorf("receiver account not found: %s", toID)
	}
	if amount <= 0 {
		return Transaction{}, errors.Errorf("amount must be > 0")
	}
	if keyIndex < 0 || keyIndex >= len(fromAccount.Wallet) {
		return Transaction{}, errors.Errorf("key index out of range")
	}
	if s.state.Blockchain.CoinDatabase[fromID] < amount {
		return Transaction{}, errors.Errorf("insufficient balance")
	}

	keyPair := fromAccount.Wallet[keyIndex]
	privateKey, err := keyPair.privateKey()
	if err != nil {
		return Transaction{}, errors.Wrap(err, "restore private key")
	}

	operationNonce := s.newNonce()
	payload := canonicalOperationPayload(fromID, toID, amount, keyIndex, operationNonce)
	signedValue, err := signature.SignData(privateKey, []byte(payload))
	if err != nil {
		return Transaction{}, errors.Wrap(err, "sign operation")
	}

	operation := BuildOperation(fromID, toID, amount, keyIndex, operationNonce, signedValue.ValueHex)
	if err := s.verifyOperation(operation, s.state.Blockchain.CoinDatabase, s.state.Blockchain.OpDatabase, nil); err != nil {
		return Transaction{}, errors.Wrap(err, "verify operation before enqueue")
	}

	for _, pendingTransaction := range s.state.Blockchain.PendingTransactions {
		for _, pendingOperation := range pendingTransaction.Operations {
			if pendingOperation.OperationID == operation.OperationID {
				return Transaction{}, errors.Errorf("operation already pending: %s", operation.OperationID)
			}
		}
	}

	transaction := BuildTransaction([]Operation{operation}, s.newNonce())
	if s.state.Blockchain.TxDatabase[transaction.TransactionID] {
		return Transaction{}, errors.Errorf("transaction already exists in history: %s", transaction.TransactionID)
	}
	if s.hasPendingTransaction(transaction.TransactionID) {
		return Transaction{}, errors.Errorf("transaction already pending: %s", transaction.TransactionID)
	}

	s.state.Blockchain.PendingTransactions = append(s.state.Blockchain.PendingTransactions, transaction)
	return transaction, nil
}

func (s *Service) AddBlock(limit int) (Block, error) {
	if limit <= 0 {
		return Block{}, errors.Errorf("limit must be > 0")
	}
	if len(s.state.Blockchain.PendingTransactions) == 0 {
		return Block{}, errors.Errorf("no pending transactions")
	}

	if limit > len(s.state.Blockchain.PendingTransactions) {
		limit = len(s.state.Blockchain.PendingTransactions)
	}

	transactions := cloneTransactions(s.state.Blockchain.PendingTransactions[:limit])
	lastBlock := s.lastBlock()
	block := NewBlock(lastBlock.Index+1, lastBlock.BlockID, transactions, nil, s.now())

	result, err := s.validateBlock(block)
	if err != nil {
		return Block{}, errors.Wrap(err, "validate block")
	}

	s.state.Blockchain.BlockHistory = append(s.state.Blockchain.BlockHistory, block)
	s.state.Blockchain.CoinDatabase = result.balances
	for _, transactionID := range result.transactionIDs {
		s.state.Blockchain.TxDatabase[transactionID] = true
	}
	for _, operationID := range result.operationIDs {
		s.state.Blockchain.OpDatabase[operationID] = true
	}
	s.state.Blockchain.PendingTransactions = cloneTransactions(s.state.Blockchain.PendingTransactions[limit:])

	return block, nil
}

func (s *Service) ValidateChain() error {
	if len(s.state.Blockchain.BlockHistory) == 0 {
		return errors.Errorf("block history is empty")
	}

	replayedBalances := make(map[string]int, len(s.state.Blockchain.CoinDatabase))
	for accountID := range s.state.Accounts {
		replayedBalances[accountID] = 0
	}

	replayedTxDatabase := make(map[string]bool)
	replayedOpDatabase := make(map[string]bool)

	for index, block := range s.state.Blockchain.BlockHistory {
		if index == 0 {
			if block.Index != 0 || block.PrevHash != genesisPrevHash {
				return errors.Errorf("invalid genesis block")
			}
		} else {
			prevBlock := s.state.Blockchain.BlockHistory[index-1]
			if block.PrevHash != prevBlock.BlockID {
				return errors.Errorf("broken prevHash at block index %d", block.Index)
			}
			if block.Index != index {
				return errors.Errorf("unexpected block index: got %d want %d", block.Index, index)
			}
		}

		if computeBlockID(block) != block.BlockID {
			return errors.Errorf("invalid block id at index %d", block.Index)
		}

		if err := s.applyFaucetGrants(block.FaucetGrants, replayedBalances); err != nil {
			return errors.Wrapf(err, "replay faucet grants for block %d", block.Index)
		}

		_, err := s.applyTransactions(block.Transactions, replayedBalances, replayedTxDatabase, replayedOpDatabase)
		if err != nil {
			return errors.Wrapf(err, "replay block %d", block.Index)
		}
	}

	if err := compareBalances(replayedBalances, s.state.Blockchain.CoinDatabase); err != nil {
		return errors.Wrap(err, "coin database mismatch")
	}

	return nil
}

func (s *Service) Balances() []BalanceEntry {
	return SortedBalances(s.state)
}

func (s *Service) Chain() []Block {
	return cloneBlocks(s.state.Blockchain.BlockHistory)
}

func (s *Service) lastBlock() Block {
	return s.state.Blockchain.BlockHistory[len(s.state.Blockchain.BlockHistory)-1]
}

func (s *Service) hasPendingTransaction(transactionID string) bool {
	for _, pendingTransaction := range s.state.Blockchain.PendingTransactions {
		if pendingTransaction.TransactionID == transactionID {
			return true
		}
	}
	return false
}

type blockValidationResult struct {
	balances       map[string]int
	transactionIDs []string
	operationIDs   []string
}

func (s *Service) validateBlock(block Block) (blockValidationResult, error) {
	lastBlock := s.lastBlock()
	if block.Index != lastBlock.Index+1 {
		return blockValidationResult{}, errors.Errorf("block index mismatch")
	}
	if block.PrevHash != lastBlock.BlockID {
		return blockValidationResult{}, errors.Errorf("block prevHash mismatch")
	}
	if computeBlockID(block) != block.BlockID {
		return blockValidationResult{}, errors.Errorf("block id mismatch")
	}

	balances := copyBalances(s.state.Blockchain.CoinDatabase)
	if err := s.applyFaucetGrants(block.FaucetGrants, balances); err != nil {
		return blockValidationResult{}, errors.Wrap(err, "apply faucet grants")
	}
	return s.applyTransactions(block.Transactions, balances, s.state.Blockchain.TxDatabase, s.state.Blockchain.OpDatabase)
}

func (s *Service) applyFaucetGrants(grants []FaucetGrant, balances map[string]int) error {
	for _, grant := range grants {
		if _, ok := s.state.Accounts[grant.AccountID]; !ok {
			return errors.Errorf("faucet grant references unknown account: %s", grant.AccountID)
		}
		if grant.Amount <= 0 {
			return errors.Errorf("faucet amount must be > 0")
		}
		if computeGrantID(grant) != grant.GrantID {
			return errors.Errorf("invalid faucet grant id: %s", grant.GrantID)
		}

		balances[grant.AccountID] += grant.Amount
	}

	return nil
}

func (s *Service) applyTransactions(
	transactions []Transaction,
	balances map[string]int,
	txDatabase map[string]bool,
	opDatabase map[string]bool,
) (blockValidationResult, error) {
	localTxs := make(map[string]bool)
	localOps := make(map[string]bool)
	transactionIDs := make([]string, 0, len(transactions))
	operationIDs := make([]string, 0)

	for _, transaction := range transactions {
		if computeTransactionID(transaction) != transaction.TransactionID {
			return blockValidationResult{}, errors.Errorf("invalid transaction id: %s", transaction.TransactionID)
		}
		if txDatabase[transaction.TransactionID] || localTxs[transaction.TransactionID] {
			return blockValidationResult{}, errors.Errorf("duplicate transaction: %s", transaction.TransactionID)
		}

		for _, operation := range transaction.Operations {
			if err := s.verifyOperation(operation, balances, opDatabase, localOps); err != nil {
				return blockValidationResult{}, errors.Wrapf(err, "verify operation %s", operation.OperationID)
			}

			balances[operation.SenderID] -= operation.Amount
			balances[operation.ReceiverID] += operation.Amount

			localOps[operation.OperationID] = true
			operationIDs = append(operationIDs, operation.OperationID)
		}

		localTxs[transaction.TransactionID] = true
		transactionIDs = append(transactionIDs, transaction.TransactionID)
	}

	return blockValidationResult{
		balances:       balances,
		transactionIDs: transactionIDs,
		operationIDs:   operationIDs,
	}, nil
}

func (s *Service) verifyOperation(
	operation Operation,
	balances map[string]int,
	opDatabase map[string]bool,
	localOps map[string]bool,
) error {
	if operation.Amount <= 0 {
		return errors.Errorf("amount must be > 0")
	}
	if computeOperationID(operation) != operation.OperationID {
		return errors.Errorf("invalid operation id: %s", operation.OperationID)
	}
	if opDatabase[operation.OperationID] {
		return errors.Errorf("duplicate operation in history: %s", operation.OperationID)
	}
	if localOps != nil && localOps[operation.OperationID] {
		return errors.Errorf("duplicate operation in block: %s", operation.OperationID)
	}

	senderAccount, ok := s.state.Accounts[operation.SenderID]
	if !ok {
		return errors.Errorf("sender account not found: %s", operation.SenderID)
	}
	if _, ok := s.state.Accounts[operation.ReceiverID]; !ok {
		return errors.Errorf("receiver account not found: %s", operation.ReceiverID)
	}
	if operation.KeyIndex < 0 || operation.KeyIndex >= len(senderAccount.Wallet) {
		return errors.Errorf("key index out of range")
	}
	if balances[operation.SenderID] < operation.Amount {
		return errors.Errorf("insufficient balance")
	}

	keyPair := senderAccount.Wallet[operation.KeyIndex]
	publicKey, err := keyPair.publicKey()
	if err != nil {
		return errors.Wrap(err, "restore public key")
	}

	if err := signature.VerifySignature(publicKey, []byte(operationPayload(operation)), signature.Signature{
		ValueHex: operation.SignatureHex,
	}); err != nil {
		return errors.Wrap(err, "verify signature")
	}

	return nil
}

func compareBalances(left, right map[string]int) error {
	leftKeys := sortedBalanceKeys(left)
	rightKeys := sortedBalanceKeys(right)
	if len(leftKeys) != len(rightKeys) {
		return errors.Errorf("balance map size mismatch")
	}
	for index := range leftKeys {
		if leftKeys[index] != rightKeys[index] {
			return errors.Errorf("balance keys mismatch")
		}
		if left[leftKeys[index]] != right[rightKeys[index]] {
			return errors.Errorf("balance mismatch for %s: got %d want %d", leftKeys[index], left[leftKeys[index]], right[rightKeys[index]])
		}
	}
	return nil
}

func sortedBalanceKeys(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func cloneBlocks(blocks []Block) []Block {
	cloned := make([]Block, len(blocks))
	for i, block := range blocks {
		cloned[i] = Block{
			Index:        block.Index,
			PrevHash:     block.PrevHash,
			Transactions: cloneTransactions(block.Transactions),
			FaucetGrants: cloneGrants(block.FaucetGrants),
			TimestampUTC: block.TimestampUTC,
			BlockID:      block.BlockID,
		}
	}
	return cloned
}
