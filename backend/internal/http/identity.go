package http

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"

	"github.com/ethereum/go-ethereum/common"

	"educachain/backend/internal/contracts"
	"educachain/backend/internal/store"
)

// Topics de verificação ERC-3643 (mesmos do deploy.js).
const (
	topicAlunoAtivo  = uint64(1)
	topicAprovadoKYC = uint64(2)
	claimSchemeSelf  = uint64(1)
)

// handleIdentityRegister (DIRECTOR) faz o onboarding de identidade ERC-3643 de
// um usuário com carteira vinculada: deploya o ONCHAINID, emite os claims da
// Diretoria (ALUNO_ATIVO, APROVADO_KYC), registra no IdentityRegistry e grava
// o endereço do ONCHAINID no users.identity_contract.
func (s *Server) handleIdentityRegister(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	var body struct {
		UserID string `json:"user_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	user, err := s.store.GetUserByID(r.Context(), body.UserID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "usuario nao encontrado")
		return
	}
	if user.WalletAddress == "" {
		writeErr(w, http.StatusBadRequest, "usuario sem carteira vinculada")
		return
	}
	if user.IdentityContract != "" {
		writeErr(w, http.StatusConflict, "identidade ja registrada")
		return
	}

	ctx := r.Context()
	// 1. Deploy do ONCHAINID (assinado pela Diretoria)
	bytecode, err := contracts.ONCHAINIDBytecode()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	onchainIDAddr, txHash, err := s.relayer.DeployContract(ctx, bytecode)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "onchainid: "+err.Error())
		return
	}
	if err := s.waitTx(ctx, txHash); err != nil {
		writeErr(w, http.StatusBadGateway, "onchainid: "+err.Error())
		return
	}

	// 2. Claims da Diretoria (emissor confiável = wallet da Diretoria)
	onchainABI, err := contracts.LoadONCHAINIDABI()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	directorAddr := common.HexToAddress(s.cfg.DirectorAddress)
	empty := []byte{}
	emptyStr := ""
	for _, topic := range []uint64{topicAlunoAtivo, topicAprovadoKYC} {
		h, err := s.relayer.SubmitOwnerTxTo(ctx, onchainIDAddr, onchainABI,
			"addClaim", new(big.Int).SetUint64(topic), new(big.Int).SetUint64(claimSchemeSelf), directorAddr, empty, empty, emptyStr)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "claim: "+err.Error())
			return
		}
		if err := s.waitTx(ctx, h); err != nil {
			writeErr(w, http.StatusBadGateway, "claim: "+err.Error())
			return
		}
	}

	// 3. Registro no IdentityRegistry
	idRegABI, err := contracts.LoadIdentityRegistryABI()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	h, err := s.relayer.SubmitOwnerTxTo(ctx, common.HexToAddress(s.cfg.IdentityRegistryAddress), idRegABI,
		"registerIdentity", common.HexToAddress(user.WalletAddress), onchainIDAddr)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "identidade: "+err.Error())
		return
	}
	if err := s.waitTx(ctx, h); err != nil {
		writeErr(w, http.StatusBadGateway, "identidade: "+err.Error())
		return
	}

	// 4. Persiste o ONCHAINID na conta e marca a identidade como verificada
	if err := s.store.SetIdentityContract(ctx, user.ID, strings.ToLower(onchainIDAddr.Hex())); err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	if err := s.store.SetVerifiedOnchain(ctx, user.ID, true); err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(ctx, claims.UserID, "IDENTIDADE_REGISTRADA", nil, h.Hex())
	writeJSON(w, http.StatusCreated, map[string]any{
		"status":            "ok",
		"wallet_address":    user.WalletAddress,
		"identity_contract": onchainIDAddr.Hex(),
		"txHash":            h.Hex(),
	})
}

// handleIdentityRemove (DIRECTOR) revoga a identidade ERC-3643 do usuário e
// limpa o identity_contract na conta.
func (s *Server) handleIdentityRemove(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	var body struct {
		UserID string `json:"user_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	user, err := s.store.GetUserByID(r.Context(), body.UserID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "usuario nao encontrado")
		return
	}
	if user.WalletAddress == "" {
		writeErr(w, http.StatusBadRequest, "usuario sem carteira vinculada")
		return
	}
	if user.IdentityContract == "" {
		writeErr(w, http.StatusBadRequest, "identidade nao registrada")
		return
	}

	idRegABI, err := contracts.LoadIdentityRegistryABI()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	h, err := s.relayer.SubmitOwnerTxTo(r.Context(), common.HexToAddress(s.cfg.IdentityRegistryAddress), idRegABI,
		"removeIdentity", common.HexToAddress(user.WalletAddress))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "identidade: "+err.Error())
		return
	}
	if err := s.waitTx(r.Context(), h); err != nil {
		writeErr(w, http.StatusBadGateway, "identidade: "+err.Error())
		return
	}
	if err := s.store.SetIdentityContract(r.Context(), user.ID, ""); err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	if err := s.store.SetVerifiedOnchain(r.Context(), user.ID, false); err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "IDENTIDADE_REMOVIDA", nil, h.Hex())
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "txHash": h.Hex()})
}

// handleTokenPause (DIRECTOR) pausa o token EDU (emergência).
func (s *Server) handleTokenPause(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	if s.cfg.EduTokenAddress == "" {
		writeErr(w, http.StatusBadRequest, "EduToken nao configurado")
		return
	}
	eduABI, err := contracts.LoadEduTokenABI()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	h, err := s.relayer.SubmitOwnerTxTo(r.Context(), common.HexToAddress(s.cfg.EduTokenAddress), eduABI, "pause")
	if err != nil {
		writeErr(w, http.StatusBadGateway, "pause: "+err.Error())
		return
	}
	if err := s.waitTx(r.Context(), h); err != nil {
		writeErr(w, http.StatusBadGateway, "pause: "+err.Error())
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "TOKEN_PAUSADO", nil, h.Hex())
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "txHash": h.Hex()})
}

// handleTokenUnpause (DIRECTOR) retoma o token EDU.
func (s *Server) handleTokenUnpause(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	if s.cfg.EduTokenAddress == "" {
		writeErr(w, http.StatusBadRequest, "EduToken nao configurado")
		return
	}
	eduABI, err := contracts.LoadEduTokenABI()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	h, err := s.relayer.SubmitOwnerTxTo(r.Context(), common.HexToAddress(s.cfg.EduTokenAddress), eduABI, "unpause")
	if err != nil {
		writeErr(w, http.StatusBadGateway, "unpause: "+err.Error())
		return
	}
	if err := s.waitTx(r.Context(), h); err != nil {
		writeErr(w, http.StatusBadGateway, "unpause: "+err.Error())
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "TOKEN_RETOMADO", nil, h.Hex())
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "txHash": h.Hex()})
}

// waitTx aguarda o recibo de uma transação enviada pelo relayer.
func (s *Server) waitTx(ctx context.Context, h common.Hash) error {
	_, err := s.provider.WaitMined(ctx, h)
	return err
}

// decodeJSON decodifica o corpo JSON da requisição.
func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(v)
}

// weiToEdu converte wei (uint256) para uma string decimal de EDU (18 casas).
func weiToEdu(wei *big.Int) string {
	whole := new(big.Int).Quo(wei, big.NewInt(1e18))
	rem := new(big.Int).Mod(wei, big.NewInt(1e18))
	if rem.Sign() == 0 {
		return whole.String()
	}
	frac := strings.TrimRight(fmt.Sprintf("%018d", rem), "0")
	return whole.String() + "." + frac
}
