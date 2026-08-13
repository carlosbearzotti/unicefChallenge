package web3

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

// Provider abstrai a conexão com a rede EVM.
type Provider struct {
	client  *ethclient.Client
	rpc     *rpc.Client
	chainID *big.Int
}

// New conecta ao RPC e resolve o chain id.
func New(rpcURL string) (*Provider, error) {
	rpcClient, err := rpc.Dial(rpcURL)
	if err != nil {
		return nil, fmt.Errorf("conectar rpc: %w", err)
	}
	client := ethclient.NewClient(rpcClient)
	chainID, err := client.ChainID(context.Background())
	if err != nil {
		return nil, fmt.Errorf("resolver chain id: %w", err)
	}
	return &Provider{client: client, rpc: rpcClient, chainID: chainID}, nil
}

// Client devolve o cliente ethers Go.
func (p *Provider) Client() *ethclient.Client { return p.client }

// ChainID devolve o chain id detectado.
func (p *Provider) ChainID() *big.Int { return p.chainID }

// CallContract executa uma view/pure function do contrato (eth_call).
func (p *Provider) CallContract(ctx context.Context, to common.Address, data []byte) ([]byte, error) {
	out, err := p.client.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, nil)
	if err != nil {
		return nil, fmt.Errorf("call contract: %w", err)
	}
	return out, nil
}

// WaitMined aguarda uma transação ser minerada pelo hash (polling) e devolve o recibo.
func (p *Provider) WaitMined(ctx context.Context, hash common.Hash) (*types.Receipt, error) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		receipt, err := p.client.TransactionReceipt(ctx, hash)
		if err == nil {
			if receipt.Status == 1 {
				return receipt, nil
			}
			return nil, fmt.Errorf("transacao revertida: %s", hash.Hex())
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

// Close encerra a conexão.
func (p *Provider) Close() {
	p.client.Close()
	p.rpc.Close()
}
