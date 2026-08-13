package http

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strings"

	"github.com/ethereum/go-ethereum/common"

	"educachain/backend/internal/contracts"
	"educachain/backend/internal/store"
)

// ---------- courses ----------

// handleCreateCourse (DIRECTOR) cria uma turma.
func (s *Server) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	body.Title = strings.TrimSpace(body.Title)
	if body.Title == "" {
		writeErr(w, http.StatusBadRequest, "titulo obrigatorio")
		return
	}
	course, err := s.store.CreateCourse(r.Context(), claims.UserID, body.Title, body.Description)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "TURMA_CRIADA", nil, "")
	writeJSON(w, http.StatusCreated, course)
}

// handleListCourses (autenticado) devolve todas as turmas.
func (s *Server) handleListCourses(w http.ResponseWriter, r *http.Request) {
	courses, err := s.store.ListCourses(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, courses)
}

// handleGetCourse devolve turma + matrículas.
func (s *Server) handleGetCourse(w http.ResponseWriter, r *http.Request) {
	course, err := s.store.GetCourse(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "turma nao encontrada")
		return
	}
	enrollments, err := s.store.ListCourseUsers(r.Context(), course.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"course":      course,
		"enrollments": enrollments,
	})
}

// handleEnrollCourse (DIRECTOR) matricula aluno ou professor em uma turma.
func (s *Server) handleEnrollCourse(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	var body struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	role := store.UserRole(strings.ToUpper(strings.TrimSpace(body.Role)))
	if role != store.RoleStudent && role != store.RoleTeacher {
		writeErr(w, http.StatusBadRequest, "papel invalido")
		return
	}
	if _, err := s.store.GetUserByID(r.Context(), body.UserID); err != nil {
		writeErr(w, http.StatusNotFound, "usuario nao encontrado")
		return
	}
	if err := s.store.EnrollInCourse(r.Context(), r.PathValue("id"), body.UserID, role); err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "MATRICULA_REGISTRADA", nil, "")
	writeJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
}

// ---------- saldo e resgate ----------

// handleBalanceV2 devolve saldo pendente (Top 5) + on-chain (aba Plataforma).
func (s *Server) handleBalanceV2(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	total, err := s.store.PendingBalance(r.Context(), claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	out := map[string]string{"pending": total, "onchain": "0"}
	if user, err := s.store.GetUserByID(r.Context(), claims.UserID); err == nil && user.WalletAddress != "" && s.cfg.EduTokenAddress != "" {
		if bal, err := s.eduBalance(r.Context(), user.WalletAddress); err == nil {
			out["onchain"] = bal
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRewards (aluno) devolve o histórico de prêmios de ciclo (Top 5).
func (s *Server) handleRewards(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	rewards, err := s.store.ListRewards(r.Context(), claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, rewards)
}

// eduBalance consulta o saldo on-chain de EDU de uma carteira via eth_call.
func (s *Server) eduBalance(ctx context.Context, wallet string) (string, error) {
	eduABI, err := contracts.LoadEduTokenABI()
	if err != nil {
		return "", err
	}
	data, err := eduABI.Pack("balanceOf", common.HexToAddress(wallet))
	if err != nil {
		return "", err
	}
	out, err := s.provider.CallContract(ctx, common.HexToAddress(s.cfg.EduTokenAddress), data)
	if err != nil {
		return "", err
	}
	res, err := eduABI.Unpack("balanceOf", out)
	if err != nil || len(res) == 0 {
		return "", err
	}
	bal, ok := res[0].(*big.Int)
	if !ok {
		return "", errors.New("saldo invalido")
	}
	return weiToEdu(bal), nil
}

// eduToWei converte uma quantidade de EDU (decimal, ex.: "50" ou "50.00000000")
// para wei (*big.Int), sem perda de precisão de ponto flutuante.
func eduToWei(s string) (*big.Int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return big.NewInt(0), nil
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	parts := strings.SplitN(s, ".", 2)
	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
	}
	if len(fracPart) > 18 {
		fracPart = fracPart[:18]
	}
	fracPart += strings.Repeat("0", 18-len(fracPart))
	digits := strings.TrimLeft(intPart+fracPart, "0")
	if digits == "" {
		digits = "0"
	}
	n, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return nil, errors.New("saldo invalido")
	}
	if neg {
		n.Neg(n)
	}
	return n, nil
}

// handleWithdraw (aluno) resgata o saldo pendente de EDU do Top 5: valida a
// identidade ERC-3643 on-chain, minta grantEdu(owner) e zera o saldo pendente.
func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	// Serializa o resgate por usuário para impedir resgate duplo em requisições
	// concorrentes (a re-checagem com FOR UPDATE no store é o backstop no banco).
	unlock := s.withdrawMu.Lock(claims.UserID)
	defer unlock()

	user, err := s.store.GetUserByID(r.Context(), claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	if user.WalletAddress == "" {
		writeErrCode(w, http.StatusBadRequest, "vincule uma carteira primeiro (link-wallet)", "WALLET_NOT_LINKED")
		return
	}
	pending, err := s.store.PendingBalance(r.Context(), claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	amountWei, err := eduToWei(pending)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "saldo invalido")
		return
	}
	if amountWei.Sign() <= 0 {
		writeErrCode(w, http.StatusBadRequest, "sem saldo pendente liberado", "NO_PENDING_BALANCE")
		return
	}

	// Identidade ERC-3643: eth_call canTransfer(EduToken, wallet) — distingue
	// "identidade nao registrada" (CL_IDENTITY_NOT_REGISTERED) de "sem claim valido"
	// (CL_NON_VERIFIED), retornando a mensagem TREX exata no campo error.
	can, trexMsg, trexCode, err := s.eduCanTransfer(r.Context(), common.HexToAddress(user.WalletAddress))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "identidade: "+err.Error())
		return
	}
	if !can {
		writeErrCode(w, http.StatusForbidden, trexMsg, trexCode)
		return
	}

	txHash, err := s.relayer.SubmitOwnerTx(r.Context(), s.contractABI,
		"grantEdu", common.HexToAddress(user.WalletAddress), amountWei)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "resgate: "+err.Error())
		return
	}

	if _, err := s.store.MarkBalanceWithdrawn(r.Context(), claims.UserID, txHash.Hex()); err != nil {
		if errors.Is(err, store.ErrNoPendingBalance) {
			writeErrCode(w, http.StatusBadRequest, "saldo ja resgatado", "ALREADY_WITHDRAWN")
			return
		}
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "EDU_RESGATADO", nil, txHash.Hex())
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"txHash": txHash.Hex(),
		"amount": amountWei.String(),
	})
}

// eduCanTransfer consulta canTransfer() no EduToken ERC-3643 via eth_call e
// devolve (podeTransferir, mensagemTREX, codigoTREX). As mensagens espelham
// TREXErrors: CL_IDENTITY_NOT_REGISTERED (0x03) => "identidade nao registrada";
// CL_NON_VERIFIED (0x02) => "destinatario nao possui identidade verificada".
func (s *Server) eduCanTransfer(ctx context.Context, addr common.Address) (bool, string, string, error) {
	if s.cfg.EduTokenAddress == "" {
		return false, "", "", errors.New("EduToken nao configurado")
	}
	eduABI, err := contracts.LoadEduTokenABI()
	if err != nil {
		return false, "", "", err
	}
	data, err := eduABI.Pack("canTransfer", addr)
	if err != nil {
		return false, "", "", err
	}
	out, err := s.provider.CallContract(ctx, common.HexToAddress(s.cfg.EduTokenAddress), data)
	if err != nil {
		return false, "", "", err
	}
	res, err := eduABI.Unpack("canTransfer", out)
	if err != nil {
		return false, "", "", err
	}
	if len(res) < 2 {
		return false, "", "", errors.New("resposta vazia de canTransfer")
	}
	can, _ := res[0].(bool)
	code, _ := res[1].([1]byte)
	msg, errCode := trexMessage(code[0])
	return can, msg, errCode, nil
}

// trexMessage converte o error code (bytes1) do T-REX em mensagem em português
// e num código estável para o frontend.
func trexMessage(code byte) (string, string) {
	switch code {
	case 0x03:
		return "identidade nao registrada", "IDENTITY_NOT_REGISTERED"
	case 0x02:
		return "destinatario nao possui identidade verificada", "IDENTITY_NOT_VERIFIED"
	default:
		return "identidade nao verificada", "IDENTITY_UNVERIFIED"
	}
}
