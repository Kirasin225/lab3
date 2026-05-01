package storage

import (
	"encoding/json"
	"os"

	"github.com/pkg/errors"

	"lab3_blockchain/blockchain"
)

const (
	filePermOwnerReadWrite = 0o600
)

func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func Load(path string) (*blockchain.State, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "read state file")
	}

	var state blockchain.State
	if err := json.Unmarshal(content, &state); err != nil {
		return nil, errors.Wrap(err, "unmarshal state")
	}

	state.Normalize()
	return &state, nil
}

func Save(path string, state *blockchain.State) error {
	state.Normalize()

	content, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return errors.Wrap(err, "marshal state")
	}

	return errors.Wrap(os.WriteFile(path, append(content, '\n'), filePermOwnerReadWrite), "write state file")
}
