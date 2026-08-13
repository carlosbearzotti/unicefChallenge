package http

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"educachain/backend/internal/auth"
	"educachain/backend/internal/config"
	"educachain/backend/internal/contracts"
	"educachain/backend/internal/relayer"
	"educachain/backend/internal/store"
	"educachain/backend/internal/web3"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/rs/cors"
)

// Server agrupa as dependências dos handlers HTTP.
type Server struct {
	cfg         *config.Config
	store       *store.Store
	auth        *auth.Service
	provider    *web3.Provider
	relayer     *relayer.Relayer
	contractABI *abi.ABI
	withdrawMu  *keyedLocks
	authLimiter *rateLimiter
	apiLimiter  *rateLimiter
}

// NewServer monta o servidor com o relayer EIP-712.
func NewServer(cfg *config.Config, st *store.Store) *Server {
	prov, err := web3.New(cfg.RPCURL)
	if err != nil {
		log.Fatalf("web3: %v", err)
	}

	priv, err := crypto.HexToECDSA(strings.TrimPrefix(cfg.DirectorPrivateKey, "0x"))
	if err != nil {
		log.Fatalf("chave da diretoria invalida: %v", err)
	}
	if cfg.DirectorAddress == "" {
		cfg.DirectorAddress = crypto.PubkeyToAddress(priv.PublicKey).Hex()
	}

	contractABI, err := contracts.LoadEducaChainABI()
	if err != nil {
		log.Fatalf("abi: %v", err)
	}

	return &Server{
		cfg:         cfg,
		store:       st,
		auth:        auth.NewService(cfg.JWTSecret, 24*time.Hour),
		provider:    prov,
		relayer:     relayer.NewRelayer(prov.Client(), prov.ChainID(), priv, common.HexToAddress(cfg.EducaChainAddress), cfg.RelayGasLimit),
		contractABI: contractABI,
		withdrawMu:  newKeyedLocks(),
		authLimiter: newRateLimiter(cfg.RateLimitAuth, time.Minute),
		apiLimiter:  newRateLimiter(cfg.RateLimitAPI, time.Minute),
	}
}

// Routes registra todas as rotas REST.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", s.handleHealth)

	// Autenticação Web2 (email/senha) + desafio para vincular carteira
	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/nonce", s.handleNonce)

	// Rotas protegidas por JWT (RBAC)
	api := http.NewServeMux()
	api.HandleFunc("POST /api/auth/link-wallet", s.handleLinkWallet)
	api.HandleFunc("GET /api/audit", s.handleAudit)

	// Jornada acadêmica off-chain + gamificação (XP × Moedas)
	api.HandleFunc("POST /api/courses", s.handleCreateCourse)
	api.HandleFunc("GET /api/courses", s.handleListCourses)
	api.HandleFunc("GET /api/courses/{id}", s.handleGetCourse)
	api.HandleFunc("POST /api/courses/{id}/enroll", s.handleEnrollCourse)
	api.HandleFunc("POST /api/achievements", s.handleCreateAchievement)
	api.HandleFunc("GET /api/achievements", s.handleListAchievements)
	api.HandleFunc("GET /api/students", s.handleListStudents)
	api.HandleFunc("GET /api/ranking", s.handleRanking)
	api.HandleFunc("POST /api/cycle/close", s.handleCycleClose)
	api.HandleFunc("GET /api/me/dashboard", s.handleMeDashboard)
	api.HandleFunc("GET /api/me/balance", s.handleBalanceV2)
	api.HandleFunc("GET /api/me/rewards", s.handleRewards)
	api.HandleFunc("GET /api/me/onchain-balance", s.handleOnchainBalance)
	api.HandleFunc("POST /api/me/withdraw", s.handleWithdraw)
	api.HandleFunc("GET /api/users", s.handleListUsers)

	// Identidade ERC-3643 e gestão do token (Fase C)
	api.HandleFunc("POST /api/identity/register", s.handleIdentityRegister)
	api.HandleFunc("POST /api/identity/remove", s.handleIdentityRemove)
	api.HandleFunc("POST /api/token/pause", s.handleTokenPause)
	api.HandleFunc("POST /api/token/unpause", s.handleTokenUnpause)

	mux.Handle("/api/", s.authMiddleware(api))

	handler := withLogging(s.rateLimit(mux))

	// CORS para desenvolvimento (frontend em :8080)
	c := cors.New(cors.Options{
		AllowedOrigins:   []string{"http://localhost:8080", "http://127.0.0.1:8080"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: true,
	})
	return c.Handler(handler)
}

// ---------- health ----------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Health(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db down"})
		return
	}
	// RPC é exigido no boot do servidor. Depois do boot, uma queda na rede EVM
	// degrada apenas as ações onchain; a plataforma Web2 segue disponível.
	onchainReady := s.cfg.EduTokenAddress != "" && s.cfg.IdentityRegistryAddress != ""
	if onchainReady {
		if _, err := s.provider.Client().BlockNumber(ctx); err != nil {
			onchainReady = false
		}
	}
	hasDirector, err := s.store.HasDirector(ctx)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db down"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"chainId":       s.provider.ChainID().Int64(),
		"contract":      s.cfg.EducaChainAddress,
		"onchainReady":  onchainReady,
		"bootstrapOpen": !hasDirector,
	})
}

// ---------- autenticação ----------

// handleRegister cria contas. O primeiro DIRECTOR (bootstrap) pode se registrar
// sem token; a partir daí, apenas a Diretoria autenticada cria usuários.
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	body.Role = strings.ToUpper(strings.TrimSpace(body.Role))

	if body.Name == "" || body.Email == "" || len(body.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "preencha nome, email e senha (minimo 8 caracteres)")
		return
	}
	role := store.UserRole(body.Role)
	if role != store.RoleDirector && role != store.RoleTeacher && role != store.RoleStudent {
		writeErr(w, http.StatusBadRequest, "papel invalido")
		return
	}

	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}

	var user *store.User
	if role == store.RoleDirector {
		// Bootstrap atômico: o primeiro DIRECTOR se registra sem token; a partir
		// daí, apenas a Diretoria autenticada cria novos diretores.
		user, err = s.store.BootstrapDirector(r.Context(), body.Name, body.Email, hash)
		if err != nil {
			if errors.Is(err, store.ErrDirectorExists) {
				if !s.isDirector(r) {
					writeErr(w, http.StatusForbidden, "somente a diretoria")
					return
				}
				user, err = s.store.CreateUser(r.Context(), body.Name, body.Email, hash, role)
			} else {
				writeErr(w, http.StatusInternalServerError, "erro interno")
				return
			}
		}
	} else {
		if !s.isDirector(r) {
			writeErr(w, http.StatusForbidden, "somente a diretoria cadastra usuarios")
			return
		}
		user, err = s.store.CreateUser(r.Context(), body.Name, body.Email, hash, role)
	}
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			writeErr(w, http.StatusConflict, "email ja cadastrado")
			return
		}
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), user.ID, "USUARIO_REGISTRADO_"+string(role), nil, "")
	writeJSON(w, http.StatusCreated, map[string]any{"id": user.ID, "role": user.Role})
}

// handleLogin autentica por email/senha e emite JWT.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	user, err := s.store.GetUserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(body.Email)))
	if err != nil || !user.IsActive {
		writeErr(w, http.StatusUnauthorized, "credenciais invalidas")
		return
	}
	if !auth.CheckPassword(user.PasswordHash, body.Password) {
		writeErr(w, http.StatusUnauthorized, "credenciais invalidas")
		return
	}
	token, err := s.auth.Issue(user.ID, user.WalletAddress, string(user.Role), "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":          token,
		"role":           user.Role,
		"user_id":        user.ID,
		"name":           user.Name,
		"email":          user.Email,
		"wallet_address": user.WalletAddress,
	})
}

// handleNonce gera o desafio para vincular uma carteira à conta (EIP-191).
func (s *Server) handleNonce(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !common.IsHexAddress(body.Address) {
		writeErr(w, http.StatusBadRequest, "endereco invalido")
		return
	}
	nonce, err := s.store.Nonce(r.Context(), strings.ToLower(body.Address))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"nonce": nonce})
}

// handleLinkWallet vincula a carteira (assinatura EIP-191) à conta autenticada.
func (s *Server) handleLinkWallet(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "token ausente")
		return
	}
	var body struct {
		Address   string `json:"address"`
		Nonce     string `json:"nonce"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "json invalido")
		return
	}
	if !common.IsHexAddress(body.Address) {
		writeErr(w, http.StatusBadRequest, "endereco invalido")
		return
	}
	addr := common.HexToAddress(body.Address)
	if !verifySignature(addr, body.Nonce, body.Signature) {
		writeErr(w, http.StatusUnauthorized, "assinatura invalida")
		return
	}
	consumed, err := s.store.ConsumeNonce(r.Context(), strings.ToLower(addr.Hex()), body.Nonce)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	if !consumed {
		writeErr(w, http.StatusUnauthorized, "nonce invalido ou expirado")
		return
	}
	if err := s.store.LinkWallet(r.Context(), claims.UserID, strings.ToLower(addr.Hex())); err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	_ = s.store.AddAudit(r.Context(), claims.UserID, "CARTEIRA_VINCULADA", nil, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---------- auditoria ----------

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.ListAudit(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

// ---------- util ----------

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		token := strings.TrimPrefix(header, "Bearer ")
		if token == header {
			writeErr(w, http.StatusUnauthorized, "token ausente")
			return
		}
		claims, err := s.auth.Parse(token)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "token invalido")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyClaims{}, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// isDirector verifica se a requisição traz JWT de Diretoria.
func (s *Server) isDirector(r *http.Request) bool {
	header := r.Header.Get("Authorization")
	token := strings.TrimPrefix(header, "Bearer ")
	if token == header {
		return false
	}
	claims, err := s.auth.Parse(token)
	if err != nil {
		return false
	}
	return claims.Role == string(store.RoleDirector)
}

func claimsFrom(ctx context.Context) *auth.Claims {
	claims, _ := ctx.Value(ctxKeyClaims{}).(*auth.Claims)
	return claims
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// writeErrCode devolve erro estruturado {error, code} para o frontend mapear a
// causa sem depender de string-matching frágil.
func writeErrCode(w http.ResponseWriter, status int, msg, errCode string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": errCode})
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

type ctxKeyClaims struct{}
