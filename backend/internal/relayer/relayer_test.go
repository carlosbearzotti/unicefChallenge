package relayer

import (
	"bytes"
	"math/big"
	"testing"

	"educachain/backend/internal/contracts"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

// TestRecoverMatchesGoEthereum valida que a recuperação manual de assinatura
// casa com o EIP-712 canônico do go-ethereum (compatível com ethers.js).
func TestRecoverMatchesGoEthereum(t *testing.T) {
	priv, err := crypto.HexToECDSA("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	if err != nil {
		t.Fatal(err)
	}
	from := crypto.PubkeyToAddress(priv.PublicKey)
	contract := common.HexToAddress("0x9fE46736679d2D9a65F0992F2272dE9f3c7fa6e0")
	chainID := big.NewInt(31337)

	metaTx := MetaTransaction{
		From:              from,
		Nonce:             big.NewInt(0),
		Expiry:            big.NewInt(2000000000),
		FunctionSignature: common.FromHex("0x"),
	}

	// Assinatura canônica via go-ethereum (mesmo layout do ethers.js).
	typed := apitypes.TypedData{
		Types: apitypes.Types{
			"EIP712Domain": {
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
				{Name: "chainId", Type: "uint256"},
				{Name: "verifyingContract", Type: "address"},
			},
			"MetaTransaction": {
				{Name: "from", Type: "address"},
				{Name: "nonce", Type: "uint256"},
				{Name: "expiry", Type: "uint256"},
				{Name: "functionSignature", Type: "bytes"},
			},
		},
		PrimaryType: "MetaTransaction",
		Domain: apitypes.TypedDataDomain{
			Name:              "EducaChain",
			Version:           "1",
			ChainId:           math.NewHexOrDecimal256(31337),
			VerifyingContract: contract.Hex(),
		},
		Message: apitypes.TypedDataMessage{
			"from":              from.Hex(),
			"nonce":             "0",
			"expiry":            "2000000000",
			"functionSignature": "0x",
		},
	}

	// Hash EIP-712 canônico via go-ethereum.
	digest, _, err := apitypes.TypedDataAndHash(typed)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := crypto.Sign(digest, priv)
	if err != nil {
		t.Fatal(err)
	}
	var r, s [32]byte
	copy(r[:], sig[0:32])
	copy(s[:], sig[32:64])
	v := sig[64] + 27

	recovered, err := RecoverAddress(metaTx, chainID, contract, v, r, s)
	if err != nil {
		t.Fatalf("RecoverAddress: %v", err)
	}
	if recovered != from {
		t.Fatalf("recuperou %s, esperava %s", recovered.Hex(), from.Hex())
	}

	// Também deve recuperar via assinatura hex.
	sigHex := common.Bytes2Hex(sig)
	rr, ss, vv, err := SigHexToRSV(sigHex)
	if err != nil {
		t.Fatal(err)
	}
	recovered2, err := RecoverAddress(metaTx, chainID, contract, vv, rr, ss)
	if err != nil {
		t.Fatal(err)
	}
	if recovered2 != from {
		t.Fatalf("hex: recuperou %s, esperava %s", recovered2.Hex(), from.Hex())
	}
}

// TestPackExecuteMetaTransaction garante que o calldata montado é decodificável
// pela ABI real do contrato (mesmos nomes de campos do struct Solidity).
func TestPackExecuteMetaTransaction(t *testing.T) {
	contractABI, err := contracts.LoadEducaChainABI()
	if err != nil {
		t.Fatal(err)
	}
	metaTx := MetaTransaction{
		From:              common.HexToAddress("0x00000000000000000000000000000000000000F1"),
		Nonce:             big.NewInt(0),
		Expiry:            big.NewInt(2000000000),
		FunctionSignature: common.FromHex("0x12345678"),
	}
	calldata, err := contractABI.Pack("executeMetaTransaction", metaTx, uint8(28), [32]byte{}, [32]byte{})
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}
	// O calldata deve começar pelo selector da função.
	sig := crypto.Keccak256([]byte("executeMetaTransaction((address,uint256,uint256,bytes),uint8,bytes32,bytes32)"))[:4]
	if !bytes.Equal(calldata[:4], sig) {
		t.Fatalf("selector incorreto: %x", calldata[:4])
	}

	// Decodifica de volta para confirmar o round-trip.
	method := contractABI.Methods["executeMetaTransaction"]
	unpacked, err := method.Inputs.Unpack(calldata[4:])
	if err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	if len(unpacked) != 4 {
		t.Fatalf("esperava 4 args, obteve %d", len(unpacked))
	}
	got := unpacked[0].(struct {
		From              common.Address `json:"from"`
		Nonce             *big.Int       `json:"nonce"`
		Expiry            *big.Int       `json:"expiry"`
		FunctionSignature []uint8        `json:"functionSignature"`
	})
	if got.From != metaTx.From || got.Nonce.Cmp(metaTx.Nonce) != 0 {
		t.Fatalf("round-trip divergiu: %+v", got)
	}
	if got.Expiry.Cmp(metaTx.Expiry) != 0 || !bytes.Equal(got.FunctionSignature, metaTx.FunctionSignature) {
		t.Fatalf("round-trip divergiu: %+v", got)
	}
}
