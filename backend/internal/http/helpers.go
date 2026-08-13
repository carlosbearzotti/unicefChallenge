package http

import (
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// keyedLocks provê locks por chave (stripe fixo) para serializar operações por
// usuário (ex.: resgate de EDU) sem crescimento de memória com o nº de chaves.
type keyedLocks struct {
	mu [32]sync.Mutex
}

func newKeyedLocks() *keyedLocks {
	return &keyedLocks{}
}

// Lock trava a stripe da chave e devolve a função que a libera.
func (k *keyedLocks) Lock(key string) func() {
	m := &k.mu[fnv1a(key)%uint32(len(k.mu))]
	m.Lock()
	return m.Unlock
}

// fnv1a é um hash rápido e estável para distribuir chaves nas stripes.
func fnv1a(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

// verifySignature valida uma assinatura EIP-191 (personal_sign) sobre o nonce
// de desafio para vincular a carteira à conta Web2.
func verifySignature(addr common.Address, nonce, sigHex string) bool {
	sig, err := hexToBytes(sigHex)
	if err != nil || len(sig) != 65 {
		return false
	}
	if sig[64] >= 27 {
		sig[64] -= 27
	}
	hash := accounts.TextHash([]byte(nonce))
	pub, err := crypto.SigToPub(hash, sig)
	if err != nil {
		return false
	}
	return crypto.PubkeyToAddress(*pub) == addr
}

func hexToBytes(s string) ([]byte, error) {
	s = strings.TrimPrefix(s, "0x")
	if len(s)%2 != 0 {
		s = "0" + s
	}
	return common.FromHex(s), nil
}
