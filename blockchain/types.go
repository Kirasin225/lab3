package blockchain

import (
	"encoding/hex"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"

	"lab3_blockchain/hashutil"
	"lab3_blockchain/rsapkcs1v15"
)

const (
	defaultAccountKeyBits = rsapkcs1v15.RSAKeyBitsMin
	rfc3339UTCFormat      = time.RFC3339Nano
)

const (
	genesisPrevHash = ""
)

type KeyPair struct {
	PublicKeyNHex  string `json:"publicKeyNHex"`
	PublicKeyE     int    `json:"publicKeyE"`
	PrivateKeyDHex string `json:"privateKeyDHex"`
	PrivateKeyPHex string `json:"privateKeyPHex,omitempty"`
	PrivateKeyQHex string `json:"privateKeyQHex,omitempty"`
}

type Account struct {
	ID     string    `json:"id"`
	Label  string    `json:"label"`
	Wallet []KeyPair `json:"wallet"`
}

type Operation struct {
	OperationID  string `json:"operationID"`
	SenderID     string `json:"senderID"`
	ReceiverID   string `json:"receiverID"`
	Amount       int    `json:"amount"`
	KeyIndex     int    `json:"keyIndex"`
	Nonce        string `json:"nonce"`
	SignatureHex string `json:"signatureHex"`
}

type Transaction struct {
	TransactionID string      `json:"transactionID"`
	Operations    []Operation `json:"operations"`
	Nonce         string      `json:"nonce"`
}

type Block struct {
	Index        int           `json:"index"`
	PrevHash     string        `json:"prevHash"`
	Transactions []Transaction `json:"transactions"`
	FaucetGrants []FaucetGrant `json:"faucetGrants"`
	TimestampUTC string        `json:"timestampUTC"`
	BlockID      string        `json:"blockID"`
}

type FaucetGrant struct {
	GrantID      string `json:"grantID"`
	AccountID    string `json:"accountID"`
	Amount       int    `json:"amount"`
	TimestampUTC string `json:"timestampUTC"`
}

type Blockchain struct {
	CoinDatabase        map[string]int  `json:"coinDatabase"`
	BlockHistory        []Block         `json:"blockHistory"`
	TxDatabase          map[string]bool `json:"txDatabase"`
	OpDatabase          map[string]bool `json:"opDatabase"`
	PendingTransactions []Transaction   `json:"pendingTransactions"`
	FaucetCoins         int             `json:"faucetCoins"`
}

type State struct {
	Accounts   map[string]Account `json:"accounts"`
	Blockchain Blockchain         `json:"blockchain"`
}

type BalanceEntry struct {
	AccountID string
	Label     string
	Balance   int
}

func NewState(faucetCoins int, now time.Time) *State {
	state := &State{
		Accounts: make(map[string]Account),
		Blockchain: Blockchain{
			CoinDatabase:        make(map[string]int),
			BlockHistory:        make([]Block, 0, 1),
			TxDatabase:          make(map[string]bool),
			OpDatabase:          make(map[string]bool),
			PendingTransactions: make([]Transaction, 0),
			FaucetCoins:         faucetCoins,
		},
	}

	genesis := NewBlock(0, genesisPrevHash, nil, nil, now)
	state.Blockchain.BlockHistory = append(state.Blockchain.BlockHistory, genesis)
	return state
}

func (s *State) Normalize() {
	if s.Accounts == nil {
		s.Accounts = make(map[string]Account)
	}
	if s.Blockchain.CoinDatabase == nil {
		s.Blockchain.CoinDatabase = make(map[string]int)
	}
	if s.Blockchain.BlockHistory == nil {
		s.Blockchain.BlockHistory = make([]Block, 0)
	}
	if s.Blockchain.TxDatabase == nil {
		s.Blockchain.TxDatabase = make(map[string]bool)
	}
	if s.Blockchain.OpDatabase == nil {
		s.Blockchain.OpDatabase = make(map[string]bool)
	}
	if s.Blockchain.PendingTransactions == nil {
		s.Blockchain.PendingTransactions = make([]Transaction, 0)
	}
}

func NewBlock(index int, prevHash string, transactions []Transaction, faucetGrants []FaucetGrant, now time.Time) Block {
	block := Block{
		Index:        index,
		PrevHash:     prevHash,
		Transactions: cloneTransactions(transactions),
		FaucetGrants: cloneGrants(faucetGrants),
		TimestampUTC: now.UTC().Format(rfc3339UTCFormat),
	}
	block.BlockID = computeBlockID(block)
	return block
}

func NewFaucetGrant(accountID string, amount int, now time.Time) FaucetGrant {
	grant := FaucetGrant{
		AccountID:    accountID,
		Amount:       amount,
		TimestampUTC: now.UTC().Format(rfc3339UTCFormat),
	}
	grant.GrantID = computeGrantID(grant)
	return grant
}

func BuildOperation(senderID, receiverID string, amount, keyIndex int, nonce, signatureHex string) Operation {
	operation := Operation{
		SenderID:     senderID,
		ReceiverID:   receiverID,
		Amount:       amount,
		KeyIndex:     keyIndex,
		Nonce:        nonce,
		SignatureHex: signatureHex,
	}
	operation.OperationID = computeOperationID(operation)
	return operation
}

func BuildTransaction(operations []Operation, nonce string) Transaction {
	transaction := Transaction{
		Operations: cloneOperations(operations),
		Nonce:      nonce,
	}
	transaction.TransactionID = computeTransactionID(transaction)
	return transaction
}

func canonicalOperationPayload(senderID, receiverID string, amount, keyIndex int, nonce string) string {
	return strings.Join([]string{
		senderID,
		receiverID,
		strconv.Itoa(amount),
		strconv.Itoa(keyIndex),
		nonce,
	}, "|")
}

func operationPayload(operation Operation) string {
	return canonicalOperationPayload(
		operation.SenderID,
		operation.ReceiverID,
		operation.Amount,
		operation.KeyIndex,
		operation.Nonce,
	)
}

func operationCanonical(operation Operation) string {
	return strings.Join([]string{
		operation.OperationID,
		operationPayload(operation),
		operation.SignatureHex,
	}, "|")
}

func transactionCanonical(transaction Transaction) string {
	items := make([]string, 0, len(transaction.Operations)+1)
	for _, operation := range transaction.Operations {
		items = append(items, operationCanonical(operation))
	}
	items = append(items, transaction.Nonce)
	return strings.Join(items, ";")
}

func blockCanonical(block Block) string {
	items := []string{
		strconv.Itoa(block.Index),
		block.PrevHash,
		block.TimestampUTC,
	}
	for _, grant := range block.FaucetGrants {
		items = append(items, grantCanonical(grant))
	}
	for _, transaction := range block.Transactions {
		items = append(items, transactionCanonical(transaction))
	}
	return strings.Join(items, ";")
}

func grantCanonical(grant FaucetGrant) string {
	return strings.Join([]string{
		grant.GrantID,
		grant.AccountID,
		strconv.Itoa(grant.Amount),
		grant.TimestampUTC,
	}, "|")
}

func computeOperationID(operation Operation) string {
	return hashutil.SHA1Hex(operationPayload(operation) + "|" + operation.SignatureHex)
}

func computeTransactionID(transaction Transaction) string {
	return hashutil.SHA1Hex(transactionCanonical(transaction))
}

func computeBlockID(block Block) string {
	return hashutil.SHA1Hex(blockCanonical(block))
}

func computeGrantID(grant FaucetGrant) string {
	return hashutil.SHA1Hex(strings.Join([]string{
		grant.AccountID,
		strconv.Itoa(grant.Amount),
		grant.TimestampUTC,
	}, "|"))
}

func cloneOperations(operations []Operation) []Operation {
	if len(operations) == 0 {
		return []Operation{}
	}

	cloned := make([]Operation, len(operations))
	copy(cloned, operations)
	return cloned
}

func cloneTransactions(transactions []Transaction) []Transaction {
	if len(transactions) == 0 {
		return []Transaction{}
	}

	cloned := make([]Transaction, len(transactions))
	for i, transaction := range transactions {
		cloned[i] = Transaction{
			TransactionID: transaction.TransactionID,
			Operations:    cloneOperations(transaction.Operations),
			Nonce:         transaction.Nonce,
		}
	}
	return cloned
}

func cloneGrants(grants []FaucetGrant) []FaucetGrant {
	if len(grants) == 0 {
		return []FaucetGrant{}
	}

	cloned := make([]FaucetGrant, len(grants))
	copy(cloned, grants)
	return cloned
}

func copyBalances(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func decodeHexToBigInt(value string) (*big.Int, error) {
	bytesValue, err := hex.DecodeString(value)
	if err != nil {
		return nil, errors.Wrap(err, "decode hex")
	}

	return new(big.Int).SetBytes(bytesValue), nil
}

func generateKeyPair(bits int) (KeyPair, error) {
	privateKey, err := rsapkcs1v15.GenerateKey(bits)
	if err != nil {
		return KeyPair{}, errors.Wrap(err, "generate rsa key pair")
	}

	return KeyPair{
		PublicKeyNHex:  hex.EncodeToString(privateKey.N.Bytes()),
		PublicKeyE:     privateKey.E,
		PrivateKeyDHex: hex.EncodeToString(privateKey.D.Bytes()),
		PrivateKeyPHex: hex.EncodeToString(privateKey.P.Bytes()),
		PrivateKeyQHex: hex.EncodeToString(privateKey.Q.Bytes()),
	}, nil
}

func (kp KeyPair) publicKey() (*rsapkcs1v15.PublicKey, error) {
	n, err := decodeHexToBigInt(kp.PublicKeyNHex)
	if err != nil {
		return nil, errors.Wrap(err, "decode public modulus")
	}

	return &rsapkcs1v15.PublicKey{
		N: n,
		E: kp.PublicKeyE,
	}, nil
}

func (kp KeyPair) privateKey() (*rsapkcs1v15.PrivateKey, error) {
	n, err := decodeHexToBigInt(kp.PublicKeyNHex)
	if err != nil {
		return nil, errors.Wrap(err, "decode public modulus")
	}

	d, err := decodeHexToBigInt(kp.PrivateKeyDHex)
	if err != nil {
		return nil, errors.Wrap(err, "decode private exponent")
	}

	var p *big.Int
	if kp.PrivateKeyPHex != "" {
		p, err = decodeHexToBigInt(kp.PrivateKeyPHex)
		if err != nil {
			return nil, errors.Wrap(err, "decode prime p")
		}
	}

	var q *big.Int
	if kp.PrivateKeyQHex != "" {
		q, err = decodeHexToBigInt(kp.PrivateKeyQHex)
		if err != nil {
			return nil, errors.Wrap(err, "decode prime q")
		}
	}

	return &rsapkcs1v15.PrivateKey{
		PublicKey: rsapkcs1v15.PublicKey{
			N: n,
			E: kp.PublicKeyE,
		},
		D: d,
		P: p,
		Q: q,
	}, nil
}

func computeAccountID(pair KeyPair) string {
	return hashutil.SHA1Hex(pair.PublicKeyNHex + "|" + strconv.Itoa(pair.PublicKeyE))
}

func SortedBalances(state *State) []BalanceEntry {
	entries := make([]BalanceEntry, 0, len(state.Accounts))
	for accountID, account := range state.Accounts {
		entries = append(entries, BalanceEntry{
			AccountID: accountID,
			Label:     account.Label,
			Balance:   state.Blockchain.CoinDatabase[accountID],
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Label == entries[j].Label {
			return entries[i].AccountID < entries[j].AccountID
		}
		return entries[i].Label < entries[j].Label
	})

	return entries
}
