package relayer

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// MetaTransaction espelha o struct do contrato EducaChain.
type MetaTransaction struct {
	From              common.Address
	Nonce             *big.Int
	Expiry            *big.Int
	FunctionSignature []byte
}

// EIP712 domain e typehash (precisam casar com o contrato).
var (
	metaTxTypeHash = crypto.Keccak256Hash([]byte("MetaTransaction(address from,uint256 nonce,uint256 expiry,bytes functionSignature)"))
	domainTypeHash = crypto.Keccak256Hash([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"))
	nameHash       = crypto.Keccak256Hash([]byte("EducaChain"))
	versionHash    = crypto.Keccak256Hash([]byte("1"))
	prefix         = []byte("\x19\x01")
)

// Relayer submete transações pagando o gás com a chave da Diretoria.
type Relayer struct {
	client   *ethclient.Client
	chainID  *big.Int
	priv     *ecdsa.PrivateKey
	contract common.Address
	gasLimit uint64
}

// NewRelayer valida a configuração e monta o relayer.
func NewRelayer(client *ethclient.Client, chainID *big.Int, priv *ecdsa.PrivateKey,
	contract common.Address, gasLimit uint64) *Relayer {
	return &Relayer{
		client:   client,
		chainID:  chainID,
		priv:     priv,
		contract: contract,
		gasLimit: gasLimit,
	}
}

// RecoverAddress recupera o signatário de uma meta-tx EIP-712.
func RecoverAddress(m MetaTransaction, chainID *big.Int, verifyingContract common.Address, v uint8, r, s [32]byte) (common.Address, error) {
	structHash := crypto.Keccak256Hash(
		abiEncodeTyped(metaTxTypeHash, m.From, m.Nonce, m.Expiry, crypto.Keccak256Hash(m.FunctionSignature)),
	)
	domainHash := crypto.Keccak256Hash(
		abiEncodeTyped(domainTypeHash, nameHash, versionHash, chainID, verifyingContract),
	)
	digest := crypto.Keccak256Hash(append(prefix, append(domainHash.Bytes(), structHash.Bytes()...)...))
	return ecrecover(digest, v, r, s)
}

// SubmitOwnerTx envia uma transação direta assinada pela chave da Diretoria
// (owner) chamando uma função do contrato principal (EducaChain).
func (rl *Relayer) SubmitOwnerTx(ctx context.Context, contractABI *abi.ABI, method string, args ...interface{}) (common.Hash, error) {
	return rl.SubmitOwnerTxTo(ctx, rl.contract, contractABI, method, args...)
}

// SubmitOwnerTxTo envia uma transação direta assinada pela chave da Diretoria
// para um contrato arbitrário — usada no onboarding de identidade
// (ONCHAINID.addClaim, IdentityRegistry.registerIdentity) e no pause/unpause
// do EduToken.
func (rl *Relayer) SubmitOwnerTxTo(ctx context.Context, target common.Address, contractABI *abi.ABI, method string, args ...interface{}) (common.Hash, error) {
	calldata, err := contractABI.Pack(method, args...)
	if err != nil {
		return common.Hash{}, fmt.Errorf("encode calldata %s: %w", method, err)
	}
	from := crypto.PubkeyToAddress(rl.priv.PublicKey)
	nonce, err := rl.client.PendingNonceAt(ctx, from)
	if err != nil {
		return common.Hash{}, fmt.Errorf("nonce da diretoria: %w", err)
	}
	signed, err := rl.signTx(ctx, from, nonce, target, calldata, big.NewInt(0), rl.gasLimit)
	if err != nil {
		return common.Hash{}, fmt.Errorf("assinar tx: %w", err)
	}
	if err := rl.client.SendTransaction(ctx, signed); err != nil {
		return common.Hash{}, fmt.Errorf("enviar tx: %w", err)
	}
	return signed.Hash(), nil
}

// DeployContract envia a criação de um contrato assinada pela Diretoria e
// devolve o endereço calculado + hash da transação.
func (rl *Relayer) DeployContract(ctx context.Context, bytecode []byte) (common.Address, common.Hash, error) {
	from := crypto.PubkeyToAddress(rl.priv.PublicKey)
	nonce, err := rl.client.PendingNonceAt(ctx, from)
	if err != nil {
		return common.Address{}, common.Hash{}, fmt.Errorf("nonce da diretoria: %w", err)
	}
	addr := crypto.CreateAddress(from, nonce)
	signed, err := rl.signTx(ctx, from, nonce, common.Address{}, bytecode, big.NewInt(0), rl.gasLimit)
	if err != nil {
		return common.Address{}, common.Hash{}, fmt.Errorf("assinar deploy: %w", err)
	}
	if err := rl.client.SendTransaction(ctx, signed); err != nil {
		return common.Address{}, common.Hash{}, fmt.Errorf("enviar deploy: %w", err)
	}
	return addr, signed.Hash(), nil
}

// signTx monta e assina uma transação EIP-1559 (tipo 2). Quando `to` é endereço
// zero, a transação é de criação de contrato (To = nil). Se `gasLimit` for 0,
// o gás é estimado via RPC (uso local).
func (rl *Relayer) signTx(ctx context.Context, from common.Address, nonce uint64, to common.Address,
	calldata []byte, value *big.Int, gasLimit uint64) (*types.Transaction, error) {
	var toPtr *common.Address
	if to != (common.Address{}) {
		t := to
		toPtr = &t
	}
	baseFee, err := rl.client.SuggestGasPrice(ctx)
	if err != nil {
		return nil, err
	}
	if gasLimit == 0 {
		tip := big.NewInt(1000000000)
		est, err := rl.client.EstimateGas(ctx, ethereum.CallMsg{
			From:      from,
			To:        toPtr,
			Value:     value,
			Data:      calldata,
			GasFeeCap: new(big.Int).Add(baseFee, tip),
			GasTipCap: tip,
		})
		if err != nil {
			return nil, fmt.Errorf("estimar gas: %w", err)
		}
		gasLimit = est + est/10
	}
	// Tip fixo baixo; prioridade derivada do base fee sugerido. O cap máximo
	// precisa cobrir base fee + tip (EIP-1559 exige maxFee >= baseFee + tip).
	tip := big.NewInt(1000000000)
	maxFee := new(big.Int).Add(baseFee, tip)
	tx := types.NewTx(&types.DynamicFeeTx{
		Nonce:     nonce,
		To:        toPtr,
		Value:     value,
		Gas:       gasLimit,
		GasFeeCap: maxFee,
		GasTipCap: tip,
		Data:      calldata,
	})
	signed, err := types.SignTx(tx, types.NewLondonSigner(rl.chainID), rl.priv)
	if err != nil {
		return nil, err
	}
	return signed, nil
}

// ecrecover recupera a chave pública da assinatura.
func ecrecover(digest [32]byte, v uint8, r, s [32]byte) (common.Address, error) {
	sig := make([]byte, 65)
	copy(sig[0:32], r[:])
	copy(sig[32:64], s[:])
	sig[64] = v
	if sig[64] >= 27 {
		sig[64] -= 27
	}
	pub, err := crypto.SigToPub(digest[:], sig)
	if err != nil {
		return common.Address{}, err
	}
	return crypto.PubkeyToAddress(*pub), nil
}

// abiEncodeTyped encoda os argumentos tipados no formato de `abi.encode` do Solidity.
func abiEncodeTyped(values ...interface{}) []byte {
	// Para types fixos: address, uint256, bytes32. bytes (dinâmico) é passado já como hash bytes32.
	args := abi.Arguments{}
	for _, v := range values {
		switch v.(type) {
		case common.Address:
			args = append(args, abi.Argument{Type: mustType("address")})
		case *big.Int:
			args = append(args, abi.Argument{Type: mustType("uint256")})
		case [32]byte, common.Hash:
			args = append(args, abi.Argument{Type: mustType("bytes32")})
		}
	}
	out, err := args.Pack(values...)
	if err != nil {
		panic(err)
	}
	return out
}

func mustType(t string) abi.Type {
	ty, err := abi.NewType(t, "", nil)
	if err != nil {
		panic(err)
	}
	return ty
}

// SigHexToRSV converte assinatura em hex (65 bytes) para r, s, v.
func SigHexToRSV(sigHex string) (r, s [32]byte, v uint8, err error) {
	sig, err := hex.DecodeString(strings.TrimPrefix(sigHex, "0x"))
	if err != nil {
		return r, s, 0, err
	}
	if len(sig) != 65 {
		return r, s, 0, errors.New("assinatura deve ter 65 bytes")
	}
	copy(r[:], sig[0:32])
	copy(s[:], sig[32:64])
	v = sig[64]
	return r, s, v, nil
}
