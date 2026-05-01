package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/pkg/errors"

	"lab3_blockchain/blockchain"
	"lab3_blockchain/storage"
)

const (
	exitCodeSuccess = 0
	exitCodeError   = 1
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)

	if err := run(os.Args[1:], os.Stdout); err != nil {
		log.Printf("%+v", err)
		os.Exit(exitCodeError)
	}

	os.Exit(exitCodeSuccess)
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		printUsage(out)
		return errors.Errorf("missing command")
	}

	switch args[0] {
	case "init":
		return runInit(args[1:], out)
	case "account":
		return runAccount(args[1:], out)
	case "faucet":
		return runFaucet(args[1:], out)
	case "tx":
		return runTx(args[1:], out)
	case "block":
		return runBlock(args[1:], out)
	case "show":
		return runShow(args[1:], out)
	case "validate":
		return runValidate(args[1:], out)
	case "-h", "--help", "help":
		printUsage(out)
		return nil
	default:
		printUsage(out)
		return errors.Errorf("unknown command: %s", args[0])
	}
}

func printUsage(out io.Writer) {
	_, _ = fmt.Fprintln(out, "Usage:")
	_, _ = fmt.Fprintln(out, "  go run . init -state ./state.json -faucet 100")
	_, _ = fmt.Fprintln(out, "  go run . account create -state ./state.json -label alice")
	_, _ = fmt.Fprintln(out, "  go run . account add-key -state ./state.json -account <accountID>")
	_, _ = fmt.Fprintln(out, "  go run . faucet -state ./state.json -account <accountID>")
	_, _ = fmt.Fprintln(out, "  go run . tx transfer -state ./state.json -from <id> -to <id> -amount 25 -key-index 0")
	_, _ = fmt.Fprintln(out, "  go run . block add -state ./state.json -limit 100")
	_, _ = fmt.Fprintln(out, "  go run . show balances -state ./state.json")
	_, _ = fmt.Fprintln(out, "  go run . show chain -state ./state.json")
	_, _ = fmt.Fprintln(out, "  go run . validate chain -state ./state.json")
}

func runInit(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	faucetCoins := fs.Int("faucet", defaultFaucetCoins, "faucet coin amount")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}
	if storage.Exists(*statePath) {
		return errors.Errorf("state file already exists: %s", *statePath)
	}

	state := blockchain.NewState(*faucetCoins, time.Now())
	if err := storage.Save(*statePath, state); err != nil {
		return errors.Wrap(err, "save state")
	}

	_, err := fmt.Fprintf(out, "OK: initialized blockchain state=%s faucet=%d\n", *statePath, *faucetCoins)
	return errors.Wrap(err, "write output")
}

func runAccount(args []string, out io.Writer) error {
	if len(args) == 0 {
		printUsage(out)
		return errors.Errorf("missing account subcommand")
	}

	switch args[0] {
	case "create":
		return runAccountCreate(args[1:], out)
	case "add-key":
		return runAccountAddKey(args[1:], out)
	default:
		printUsage(out)
		return errors.Errorf("unknown account subcommand: %s", args[0])
	}
}

func runAccountCreate(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("account create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	label := fs.String("label", "", "human-friendly label")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}
	if strings.TrimSpace(*label) == "" {
		return errors.Errorf("label must not be empty")
	}

	state, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	account, err := service.CreateAccount(*label)
	if err != nil {
		return errors.Wrap(err, "create account")
	}
	if err := storage.Save(*statePath, state); err != nil {
		return errors.Wrap(err, "save state")
	}

	_, err = fmt.Fprintf(out, "ACCOUNT %s %s\n", account.ID, account.Label)
	return errors.Wrap(err, "write output")
}

func runAccountAddKey(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("account add-key", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	accountID := fs.String("account", "", "account id")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}
	if *accountID == "" {
		return errors.Errorf("missing -account")
	}

	state, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	if _, err := service.AddKeyPair(*accountID); err != nil {
		return errors.Wrap(err, "add key pair")
	}
	if err := storage.Save(*statePath, state); err != nil {
		return errors.Wrap(err, "save state")
	}

	keyCount := len(service.State().Accounts[*accountID].Wallet)
	_, err = fmt.Fprintf(out, "OK: added key index=%d account=%s\n", keyCount-1, *accountID)
	return errors.Wrap(err, "write output")
}

func runFaucet(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("faucet", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	accountID := fs.String("account", "", "account id")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}
	if *accountID == "" {
		return errors.Errorf("missing -account")
	}

	state, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	grant, err := service.GrantFaucet(*accountID)
	if err != nil {
		return errors.Wrap(err, "grant faucet")
	}
	if err := storage.Save(*statePath, state); err != nil {
		return errors.Wrap(err, "save state")
	}

	_, err = fmt.Fprintf(out, "OK: faucet grant=%s account=%s amount=%d\n", grant.GrantID, grant.AccountID, grant.Amount)
	return errors.Wrap(err, "write output")
}

func runTx(args []string, out io.Writer) error {
	if len(args) == 0 {
		printUsage(out)
		return errors.Errorf("missing tx subcommand")
	}

	switch args[0] {
	case "transfer":
		return runTxTransfer(args[1:], out)
	default:
		printUsage(out)
		return errors.Errorf("unknown tx subcommand: %s", args[0])
	}
}

func runTxTransfer(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("tx transfer", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	fromID := fs.String("from", "", "sender account id")
	toID := fs.String("to", "", "receiver account id")
	amount := fs.Int("amount", 0, "transfer amount")
	keyIndex := fs.Int("key-index", 0, "wallet key index")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}
	if *fromID == "" || *toID == "" {
		return errors.Errorf("missing -from or -to")
	}

	state, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	transaction, err := service.CreateTransferTransaction(*fromID, *toID, *amount, *keyIndex)
	if err != nil {
		return errors.Wrap(err, "create transfer transaction")
	}
	if err := storage.Save(*statePath, state); err != nil {
		return errors.Wrap(err, "save state")
	}

	_, err = fmt.Fprintf(out, "TX %s\n", transaction.TransactionID)
	return errors.Wrap(err, "write output")
}

func runBlock(args []string, out io.Writer) error {
	if len(args) == 0 {
		printUsage(out)
		return errors.Errorf("missing block subcommand")
	}

	switch args[0] {
	case "add":
		return runBlockAdd(args[1:], out)
	default:
		printUsage(out)
		return errors.Errorf("unknown block subcommand: %s", args[0])
	}
}

func runBlockAdd(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("block add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	limit := fs.Int("limit", defaultBlockTxLimit, "max pending transactions to include")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}

	state, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	block, err := service.AddBlock(*limit)
	if err != nil {
		return errors.Wrap(err, "add block")
	}
	if err := storage.Save(*statePath, state); err != nil {
		return errors.Wrap(err, "save state")
	}

	_, err = fmt.Fprintf(out, "BLOCK %s index=%d tx=%d\n", block.BlockID, block.Index, len(block.Transactions))
	return errors.Wrap(err, "write output")
}

func runShow(args []string, out io.Writer) error {
	if len(args) == 0 {
		printUsage(out)
		return errors.Errorf("missing show subcommand")
	}

	switch args[0] {
	case "balances":
		return runShowBalances(args[1:], out)
	case "chain":
		return runShowChain(args[1:], out)
	default:
		printUsage(out)
		return errors.Errorf("unknown show subcommand: %s", args[0])
	}
}

func runShowBalances(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("show balances", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}

	_, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	for _, entry := range service.Balances() {
		if _, err := fmt.Fprintf(out, "BALANCE %s %s %d\n", entry.AccountID, entry.Label, entry.Balance); err != nil {
			return errors.Wrap(err, "write output")
		}
	}
	return nil
}

func runShowChain(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("show chain", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	if err := fs.Parse(args); err != nil {
		return errors.Wrap(err, "parse flags")
	}

	_, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	for _, block := range service.Chain() {
		if _, err := fmt.Fprintf(out, "BLOCK %d %s prev=%s tx=%d grants=%d\n", block.Index, block.BlockID, block.PrevHash, len(block.Transactions), len(block.FaucetGrants)); err != nil {
			return errors.Wrap(err, "write output")
		}
	}

	if _, err := fmt.Fprintf(out, "PENDING %d\n", len(service.State().Blockchain.PendingTransactions)); err != nil {
		return errors.Wrap(err, "write output")
	}
	return nil
}

func runValidate(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "chain" {
		printUsage(out)
		return errors.Errorf("expected: validate chain")
	}

	fs := flag.NewFlagSet("validate chain", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	statePath := fs.String("state", defaultStatePath, "path to state file")
	if err := fs.Parse(args[1:]); err != nil {
		return errors.Wrap(err, "parse flags")
	}

	_, service, err := loadService(*statePath)
	if err != nil {
		return err
	}

	if err := service.ValidateChain(); err != nil {
		return errors.Wrap(err, "validate chain")
	}

	_, err = fmt.Fprintln(out, "OK")
	return errors.Wrap(err, "write output")
}

func loadService(path string) (*blockchain.State, *blockchain.Service, error) {
	if !storage.Exists(path) {
		return nil, nil, errors.Errorf("state file not found: %s", path)
	}

	state, err := storage.Load(path)
	if err != nil {
		return nil, nil, errors.Wrap(err, "load state")
	}

	return state, blockchain.NewService(state), nil
}
