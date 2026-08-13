// Package contracts carrega as ABIs e o bytecode dos contratos embutidos no binário.
package contracts

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

//go:embed abi/*.json abi/*.bin
var abiFS embed.FS

// LoadIdentityRegistryABI devolve a ABI mínima da IdentityRegistry usada na
// verificação e no registro de identidade (isVerified/registerIdentity/removeIdentity).
func LoadIdentityRegistryABI() (*abi.ABI, error) {
	return loadABI("abi/IdentityRegistry.json")
}

// LoadONCHAINIDABI devolve a ABI mínima do ONCHAINID (addClaim) usada no onboarding.
func LoadONCHAINIDABI() (*abi.ABI, error) {
	return loadABI("abi/ONCHAINID.json")
}

// LoadEduTokenABI devolve a ABI mínima do EduToken (balanceOf/pause/unpause).
func LoadEduTokenABI() (*abi.ABI, error) {
	return loadABI("abi/EduToken.json")
}

// ONCHAINIDBytecode devolve o bytecode de criação do ONCHAINID decodificado
// (o .bin embutido é texto hex 0x-prefixado).
func ONCHAINIDBytecode() ([]byte, error) {
	raw, err := abiFS.ReadFile("abi/ONCHAINID.bin")
	if err != nil {
		return nil, fmt.Errorf("ler bytecode onchainid: %w", err)
	}
	hexStr := strings.TrimSpace(string(raw))
	hexStr = strings.TrimPrefix(hexStr, "0x")
	bin, err := hex.DecodeString(hexStr)
	if err != nil {
		return nil, fmt.Errorf("decodificar bytecode onchainid: %w", err)
	}
	return bin, nil
}

// LoadEducaChainABI devolve a ABI do EducaChain para encoding/decoding.
// Remove as entradas de tipo "error" (reverts nomeados), que o abi.JSON do
// go-ethereum não suporta.
func LoadEducaChainABI() (*abi.ABI, error) {
	body, err := abiFS.ReadFile("abi/EducaChain.json")
	if err != nil {
		return nil, fmt.Errorf("ler abi embutida: %w", err)
	}
	var raw struct {
		ABI json.RawMessage `json:"abi"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parse artifact: %w", err)
	}
	var entries []map[string]any
	if err := json.Unmarshal(raw.ABI, &entries); err != nil {
		return nil, fmt.Errorf("parse abi: %w", err)
	}
	filtered := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		if e["type"] == "error" {
			continue
		}
		filtered = append(filtered, e)
	}
	clean, err := json.Marshal(filtered)
	if err != nil {
		return nil, err
	}
	parsed, err := abi.JSON(strings.NewReader(string(clean)))
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func loadABI(file string) (*abi.ABI, error) {
	body, err := abiFS.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("ler abi %s: %w", file, err)
	}
	parsed, err := abi.JSON(strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("parse abi %s: %w", file, err)
	}
	return &parsed, nil
}
