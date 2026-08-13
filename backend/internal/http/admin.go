package http

import (
	"net/http"

	"educachain/backend/internal/store"
)

// handleListUsers lista usuários ativos (apenas Diretoria).
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// handleListStudents lista alunos ativos (autenticado, para seleção do professor).
func (s *Server) handleListStudents(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	students, err := s.store.ListStudents(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, students)
}

// handleOnchainBalance devolve o saldo de EDU on-chain da carteira vinculada.
func (s *Server) handleOnchainBalance(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	user, err := s.store.GetUserByID(r.Context(), claims.UserID)
	if err != nil || user.WalletAddress == "" {
		writeJSON(w, http.StatusOK, map[string]any{"balance": "0", "wallet": ""})
		return
	}
	bal, err := s.eduBalance(r.Context(), user.WalletAddress)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "saldo: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"balance": bal, "wallet": user.WalletAddress})
}
