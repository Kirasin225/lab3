# Lab 3: Custom Blockchain for Test Token Accounting

This project implements a minimal single-node blockchain without decentralization, consensus, or networking. The system models internal accounting for test tokens between user accounts and supports signed operations, transactions, a mempool, blocks, and full chain integrity validation.

## Terms of Reference

### System Overview and Purpose
The product demonstrates core blockchain mechanics using a test-token transfer system. A user can create accounts, top up balances through a faucet, create signed transactions, include them in blocks, and verify the integrity of the full history.

### System Boundary
The system includes:
- local state storage in a JSON file;
- local RSA key generation;
- explicit signature wrapper for signing and verification;
- operation, transaction, and block creation and validation;
- full chain integrity verification.

The system does not include:
- p2p networking;
- consensus;
- mining;
- smart contracts;
- real token economics.

### External Interactions
- a `state.json` file is used to persist state;
- standard Go cryptographic primitives are used for SHA-1 and RSA prime generation;
- CLI is the only user-facing interface.

### Product Functions
- initialize the blockchain with a genesis block;
- create accounts and add new keys to a wallet;
- issue test coins through a faucet;
- create signed transfer operations;
- assemble transactions and place them into a mempool;
- issue faucet grants through dedicated blockchain blocks;
- create a block from pending transactions;
- inspect balances and chain structure;
- fully validate the stored history.

### Security Requirements
- every operation must be signed with the sender private key;
- every signature must match the sender public key stored in the wallet;
- the sender must not spend more tokens than currently available;
- duplicate `operationID` and `transactionID` values must be rejected;
- `prevHash` linkage and `blockID` correctness must be verified.

### User Characteristics
The expected user is:
- a student or instructor demonstrating blockchain mechanics;
- a technical user working from the command line;
- an auditor who wants to verify history integrity independently.

### Constraints
- one local node only;
- one JSON state file per chain;
- SHA-1 is used for educational compatibility with the lab specification;
- RSA PKCS#1 v1.5 + SHA-1 is used to sign operations;
- every balance change is committed through block history, including faucet issuance.

## Class Diagram

```mermaid
classDiagram
    class Hash {
        +SHA1Hex(input string) string
    }

    class Signature {
        +ValueHex string
        +SignData(privateKey, message) Signature
        +VerifySignature(publicKey, message, signature) bool
    }

    class KeyPair {
        +PublicKeyNHex string
        +PublicKeyE int
        +PrivateKeyDHex string
        +PrivateKeyPHex string
        +PrivateKeyQHex string
    }

    class Account {
        +ID string
        +Label string
        +Wallet []KeyPair
    }

    class Operation {
        +OperationID string
        +SenderID string
        +ReceiverID string
        +Amount int
        +KeyIndex int
        +Nonce string
        +SignatureHex string
    }

    class Transaction {
        +TransactionID string
        +Operations []Operation
        +Nonce string
    }

    class Block {
        +Index int
        +PrevHash string
        +Transactions []Transaction
        +FaucetGrants []FaucetGrant
        +TimestampUTC string
        +BlockID string
    }

    class Blockchain {
        +CoinDatabase map[string]int
        +BlockHistory []Block
        +TxDatabase map[string]bool
        +OpDatabase map[string]bool
        +PendingTransactions []Transaction
        +FaucetCoins int
    }

    class FaucetGrant {
        +GrantID string
        +AccountID string
        +Amount int
        +TimestampUTC string
    }

    class State {
        +Accounts map[string]Account
        +Blockchain Blockchain
    }

    Account "1" --> "*" KeyPair
    Operation "1" --> "1" Signature
    Transaction "1" --> "*" Operation
    Block "1" --> "*" Transaction
    Block "1" --> "*" FaucetGrant
    State "1" --> "*" Account
    State "1" --> "1" Blockchain
```

## Commands

```bash
go run . init -state ./state.json -faucet 100
go run . account create -state ./state.json -label alice
go run . account create -state ./state.json -label bob
go run . faucet -state ./state.json -account <alice_id>
go run . tx transfer -state ./state.json -from <alice_id> -to <bob_id> -amount 25 -key-index 0
go run . block add -state ./state.json -limit 100
go run . show balances -state ./state.json
go run . show chain -state ./state.json
go run . validate chain -state ./state.json
```

## Example Flow
1. Initialize the chain with `init`.
2. Create two accounts.
3. Issue test coins to the first account through `faucet`; the command commits a dedicated faucet block.
4. Create a transfer transaction through `tx transfer`.
5. Add a block through `block add`.
6. Inspect balances and verify the chain through `validate chain`.

## Tests

```bash
go test ./...
go vet ./...
```
