package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"educachain/backend/internal/store"
)

// handleCreateAchievement (TEACHER) registra uma conquista do aluno e soma XP.
func (s *Server) handleCreateAchievement(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleTeacher) {
		writeErr(w, http.StatusForbidden, "somente professores registram conquistas")
		return
	}
	var body struct {
		StudentID string `json:"student_id"`
		CourseID  string `json:"course_id"`
		Title     string `json:"title"`
		XP        int64  `json:"xp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	body.Title = strings.TrimSpace(body.Title)
	body.CourseID = strings.TrimSpace(body.CourseID)
	if body.Title == "" {
		writeErr(w, http.StatusBadRequest, "titulo obrigatorio")
		return
	}
	if len(body.Title) > 100 {
		writeErr(w, http.StatusBadRequest, "titulo muito longo (maximo 100)")
		return
	}
	if body.XP <= 0 {
		writeErr(w, http.StatusBadRequest, "xp deve ser maior que zero")
		return
	}
	student, err := s.store.GetUserByID(r.Context(), body.StudentID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "aluno nao encontrado")
		return
	}
	if student.Role != store.RoleStudent {
		writeErr(w, http.StatusBadRequest, "destinatario deve ser aluno")
		return
	}
	if body.CourseID != "" {
		if _, err := s.store.GetCourse(r.Context(), body.CourseID); err != nil {
			writeErr(w, http.StatusNotFound, "turma nao encontrada")
			return
		}
	}
	ach, err := s.store.RecordAchievement(r.Context(), claims.UserID, student.ID, body.CourseID, body.Title, body.XP)
	if err != nil {
		if err == store.ErrInvalidXp {
			writeErr(w, http.StatusBadRequest, "xp deve ser maior que zero")
			return
		}
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "CONQUISTA_REGISTRADA", nil, "")
	writeJSON(w, http.StatusCreated, ach)
}

// handleRanking devolve o ranking de XP da escola (autenticado).
func (s *Server) handleRanking(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	ranking, err := s.store.Ranking(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	season, _ := s.store.SeasonAtual(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"season":  season,
		"ranking": ranking,
	})
}

// handleMeDashboard devolve o painel de gamificação do usuário autenticado.
func (s *Server) handleMeDashboard(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	dash, err := s.store.StudentDashboard(r.Context(), claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	user, err := s.store.GetUserByID(r.Context(), claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metrics":             dash.Metrics,
		"position":            dash.Position,
		"ranking_total":       dash.RankingTotal,
		"achievements":        dash.Achievements,
		"wallet_address":      user.WalletAddress,
		"is_verified_onchain": user.IsVerifiedOnchain,
	})
}

// handleListAchievements (TEACHER) devolve as conquistas registradas pelo professor.
func (s *Server) handleListAchievements(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	if claims.Role != string(store.RoleTeacher) {
		writeErr(w, http.StatusForbidden, "somente professores")
		return
	}
	list, err := s.store.ListAchievementsByTeacher(r.Context(), claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleCycleClose (DIRECTOR) fecha o ciclo manualmente (Top 5).
func (s *Server) handleCycleClose(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil || claims.Role != string(store.RoleDirector) {
		writeErr(w, http.StatusForbidden, "somente a diretoria")
		return
	}
	res, err := s.store.CloseCycle(r.Context(), s.cfg.CycleTopN, s.cfg.CycleRewardPerWinner, s.cfg.CycleResetXP, claims.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "CICLO_FECHADO", nil, res.CycleID)
	writeJSON(w, http.StatusOK, res)
}
