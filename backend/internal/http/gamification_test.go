package http

import (
	"context"
	"net/http"
	"os"
	"testing"

	"educachain/backend/internal/config"
)

// testConfigDB monta um Config para testes HTTP de gamificação. O NewServer
// monta o relayer (RPC + chave + EducaChain), então o ambiente Hardhat é
// necessário; pula se estiver incompleto.
func testConfigDB(t *testing.T) *config.Config {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	rpc := os.Getenv("TEST_RPC_URL")
	key := os.Getenv("TEST_DIRECTOR_PRIVATE_KEY")
	chain := os.Getenv("TEST_EDUCACHAIN_ADDRESS")
	if url == "" || rpc == "" || key == "" || chain == "" {
		t.Skip("ambiente de integracao (DB + RPC + chave) nao configurado; pulando teste")
	}
	return &config.Config{
		Port:                 "0",
		DatabaseURL:          url,
		JWTSecret:            "test-secret",
		DirectorPrivateKey:   key,
		RPCURL:               rpc,
		EducaChainAddress:    chain,
		CycleTopN:            5,
		CycleRewardPerWinner: "50",
		CycleResetXP:         true,
		RateLimitAuth:        10,
		RateLimitAPI:         120,
	}
}

// TestAchievementsAndCycleHTTP valida o fluxo gamificado via API: professor
// registra conquistas (XP), ranking, fechamento do ciclo (Top 5) e saldo.
func TestAchievementsAndCycleHTTP(t *testing.T) {
	cfg := testConfigDB(t)
	st := openTestStore(t, cfg.DatabaseURL)
	ctx := context.Background()

	srv := NewServer(cfg, st)
	h := srv.Routes()

	// Bootstrap + login Diretoria
	code, _ := doJSON(t, h, "POST", "/api/auth/register", "", map[string]any{
		"name": "Diretoria", "email": "dir@gam", "password": "senha-secreta-1", "role": "DIRECTOR",
	})
	if code != http.StatusCreated {
		t.Fatalf("bootstrap diretor: %d", code)
	}
	_, login := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "dir@gam", "password": "senha-secreta-1"})
	dirToken := login["token"].(string)

	// Professor
	code, _ = doJSON(t, h, "POST", "/api/auth/register", dirToken, map[string]any{
		"name": "Professor", "email": "prof@gam", "password": "senha-secreta-2", "role": "TEACHER",
	})
	if code != http.StatusCreated {
		t.Fatalf("cadastrar professor: %d", code)
	}
	_, loginT := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "prof@gam", "password": "senha-secreta-2"})
	teacherToken := loginT["token"].(string)

	// Dois alunos
	registerStudent := func(name, email string) string {
		code, _ := doJSON(t, h, "POST", "/api/auth/register", dirToken, map[string]any{
			"name": name, "email": email, "password": "senha-secreta-3", "role": "STUDENT",
		})
		if code != http.StatusCreated {
			t.Fatalf("cadastrar %s: %d", name, code)
		}
		_, l := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": email, "password": "senha-secreta-3"})
		return l["token"].(string)
	}
	student1Token := registerStudent("Aluno 1", "a1@gam")
	_ = registerStudent("Aluno 2", "a2@gam")

	user1, err := st.GetUserByEmail(ctx, "a1@gam")
	if err != nil {
		t.Fatalf("buscar aluno 1: %v", err)
	}
	user2, err := st.GetUserByEmail(ctx, "a2@gam")
	if err != nil {
		t.Fatalf("buscar aluno 2: %v", err)
	}

	// Professor registra conquistas de XP
	code, ach := doJSON(t, h, "POST", "/api/achievements", teacherToken, map[string]any{
		"student_id": user1.ID, "title": "Prova de Algebra", "xp": 100,
	})
	if code != http.StatusCreated {
		t.Fatalf("conquista: status %d body=%v", code, ach)
	}
	code, _ = doJSON(t, h, "POST", "/api/achievements", teacherToken, map[string]any{
		"student_id": user2.ID, "title": "Leitura", "xp": 40,
	})
	if code != http.StatusCreated {
		t.Fatalf("conquista s2: %d", code)
	}

	// Aluno não pode registrar conquista (só professor)
	code, _ = doJSON(t, h, "POST", "/api/achievements", student1Token, map[string]any{
		"student_id": user2.ID, "title": "invasao", "xp": 999,
	})
	if code != http.StatusForbidden {
		t.Fatalf("aluno deveria ser bloqueado: %d", code)
	}

	// XP inválido
	code, _ = doJSON(t, h, "POST", "/api/achievements", teacherToken, map[string]any{
		"student_id": user1.ID, "title": "zero", "xp": 0,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("xp zero deveria ser rejeitado: %d", code)
	}

	// Dashboard do aluno 1
	code, dash := doJSON(t, h, "GET", "/api/me/dashboard", student1Token, nil)
	if code != http.StatusOK {
		t.Fatalf("dashboard: %d", code)
	}
	metrics := dash["metrics"].(map[string]any)
	if metrics["current_xp_points"].(float64) != 100 {
		t.Fatalf("xp esperado 100, got %v", metrics["current_xp_points"])
	}
	if dash["position"].(float64) != 1 {
		t.Fatalf("posicao esperada 1, got %v", dash["position"])
	}

	// Ranking
	code, rankBody := doJSON(t, h, "GET", "/api/ranking", dirToken, nil)
	if code != http.StatusOK {
		t.Fatalf("ranking: %d", code)
	}
	ranking := rankBody["ranking"].([]any)
	if len(ranking) != 2 {
		t.Fatalf("ranking esperado 2, got %d", len(ranking))
	}

	// Fechamento do ciclo (Top 5) pela Diretoria
	code, cycle := doJSON(t, h, "POST", "/api/cycle/close", dirToken, nil)
	if code != http.StatusOK {
		t.Fatalf("ciclo: %d body=%v", code, cycle)
	}
	if cycle["season"].(float64) != 1 {
		t.Fatalf("season esperado 1, got %v", cycle["season"])
	}
	awards := cycle["awards"].([]any)
	if len(awards) != 2 {
		t.Fatalf("premios esperados 2, got %d", len(awards))
	}

	// Saldo pendente creditado
	code, bal := doJSON(t, h, "GET", "/api/me/balance", student1Token, nil)
	if code != http.StatusOK || bal["pending"] != "50.00000000" {
		t.Fatalf("saldo esperado 50.00000000, got %v", bal)
	}

	// Histórico de recompensas
	code, rewards := doJSONArr(t, h, "GET", "/api/me/rewards", student1Token, nil)
	if code != http.StatusOK || len(rewards) != 1 {
		t.Fatalf("rewards esperado 1, got %v", rewards)
	}

	// Withdraw sem carteira vinculada -> 400 (sem ir à blockchain)
	code, wd := doJSON(t, h, "POST", "/api/me/withdraw", student1Token, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("withdraw sem carteira deveria falhar: %d body=%v", code, wd)
	}
}
