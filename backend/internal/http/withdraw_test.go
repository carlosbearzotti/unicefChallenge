package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"educachain/backend/internal/config"
)

// testConfig monta o Config a partir de variáveis de ambiente do stack Hardhat.
// Pula os testes se o ambiente (TEST_DATABASE_URL, RPC, chave) não estiver pronto.
func testConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := &config.Config{
		Port:                    "0",
		DatabaseURL:             os.Getenv("TEST_DATABASE_URL"),
		JWTSecret:               "test-secret",
		DirectorAddress:         os.Getenv("TEST_DIRECTOR_ADDRESS"),
		DirectorPrivateKey:      os.Getenv("TEST_DIRECTOR_PRIVATE_KEY"),
		RPCURL:                  os.Getenv("TEST_RPC_URL"),
		EduTokenAddress:         os.Getenv("TEST_EDU_TOKEN_ADDRESS"),
		EducaChainAddress:       os.Getenv("TEST_EDUCACHAIN_ADDRESS"),
		IdentityRegistryAddress: os.Getenv("TEST_IDENTITY_REGISTRY_ADDRESS"),
		RelayGasLimit:           2500000,
		CycleTopN:               5,
		CycleRewardPerWinner:    "50",
		CycleResetXP:            true,
	}
	if cfg.DatabaseURL == "" || cfg.DirectorPrivateKey == "" || cfg.RPCURL == "" ||
		cfg.EducaChainAddress == "" || cfg.IdentityRegistryAddress == "" {
		t.Skip("ambiente de integracao nao configurado; pulando teste de withdraw")
	}
	return cfg
}

// doJSON executa uma requisição JSON e devolve status + corpo.
func doJSON(t *testing.T, h http.Handler, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	code, raw := doReq(t, h, method, path, token, body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return code, out
}

// doJSONArr executa uma requisição JSON cujo corpo é um array.
func doJSONArr(t *testing.T, h http.Handler, method, path, token string, body any) (int, []any) {
	t.Helper()
	code, raw := doReq(t, h, method, path, token, body)
	var out []any
	_ = json.Unmarshal(raw, &out)
	return code, out
}

// doReq executa a requisição e devolve o corpo bruto.
func doReq(t *testing.T, h http.Handler, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// bootstrapDiretor cria a Diretoria e devolve o token (helper dos testes E2E).
func bootstrapDiretor(t *testing.T, h http.Handler, email string) string {
	t.Helper()
	code, _ := doJSON(t, h, "POST", "/api/auth/register", "", map[string]any{
		"name": "Diretoria", "email": email, "password": "senha-secreta-1", "role": "DIRECTOR",
	})
	if code != http.StatusCreated {
		t.Fatalf("bootstrap diretor: %d", code)
	}
	_, login := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": email, "password": "senha-secreta-1"})
	return login["token"].(string)
}

// registrarUsuario cria um usuário via API e devolve {token, user_id}.
func registrarUsuario(t *testing.T, h http.Handler, dirToken, name, email, role string) (string, string) {
	t.Helper()
	code, _ := doJSON(t, h, "POST", "/api/auth/register", dirToken, map[string]any{
		"name": name, "email": email, "password": "senha-secreta-2", "role": role,
	})
	if code != http.StatusCreated {
		t.Fatalf("cadastrar %s (%s): %d", name, role, code)
	}
	_, l := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": email, "password": "senha-secreta-2"})
	return l["token"].(string), l["user_id"].(string)
}

// TestWithdrawFlowEndToEnd exercita o ciclo completo do Top 5: professor registra
// conquista (XP), Diretoria fecha o ciclo, o aluno recebe saldo pendente e
// resgata on-chain (grantEdu da Diretoria) com identidade ERC-3643 verificada.
func TestWithdrawFlowEndToEnd(t *testing.T) {
	cfg := testConfig(t)
	st := openTestStore(t, cfg.DatabaseURL)
	ctx := context.Background()

	srv := NewServer(cfg, st)
	h := srv.Routes()
	dirToken := bootstrapDiretor(t, h, "dir@withdraw")

	// Professor e aluno
	_, teacherID := registrarUsuario(t, h, dirToken, "Professor", "prof@withdraw", "TEACHER")
	_, loginT := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "prof@withdraw", "password": "senha-secreta-2"})
	teacherToken := loginT["token"].(string)
	studentToken, studentID := registrarUsuario(t, h, dirToken, "Aluno", "aluno@withdraw", "STUDENT")

	// Turma + matrícula do aluno
	code, course := doJSON(t, h, "POST", "/api/courses", dirToken, map[string]any{
		"title": "Matematica", "description": "turma e2e",
	})
	if code != http.StatusCreated {
		t.Fatalf("criar turma: %d", code)
	}
	courseID := course["id"].(string)
	code, _ = doJSON(t, h, "POST", "/api/courses/"+courseID+"/enroll", dirToken, map[string]any{
		"user_id": studentID, "role": "STUDENT",
	})
	if code != http.StatusCreated {
		t.Fatalf("matricular: %d", code)
	}

	// Professor registra conquista (XP 100) — topo do ranking
	code, ach := doJSON(t, h, "POST", "/api/achievements", teacherToken, map[string]any{
		"student_id": studentID, "course_id": courseID, "title": "Prova de Algebra", "xp": 100,
	})
	if code != http.StatusCreated {
		t.Fatalf("conquista: %d body=%v", code, ach)
	}

	// Fecha o ciclo: o aluno (Top 1) recebe 50 EDU pendentes
	code, cycle := doJSON(t, h, "POST", "/api/cycle/close", dirToken, nil)
	if code != http.StatusOK {
		t.Fatalf("ciclo: %d body=%v", code, cycle)
	}

	// Saldo pendente de 50 EDU
	code, bal := doJSON(t, h, "GET", "/api/me/balance", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("saldo: %d", code)
	}
	if bal["pending"] != "50.00000000" {
		t.Fatalf("saldo pendente esperado 50.00000000, got %v", bal["pending"])
	}

	// Vincula a carteira com identidade verificada (studentB do deploy.js)
	user, err := st.GetUserByEmail(ctx, "aluno@withdraw")
	if err != nil {
		t.Fatalf("buscar aluno: %v", err)
	}
	wallet := strings.ToLower(os.Getenv("TEST_STUDENT_WALLET"))
	if wallet == "" {
		t.Fatal("TEST_STUDENT_WALLET e obrigatorio para o E2E")
	}
	if err := st.LinkWallet(ctx, user.ID, wallet); err != nil {
		t.Fatalf("vincular carteira: %v", err)
	}

	// Resgate on-chain (grantEdu) — 50 EDU = 50e18 wei
	code, wd := doJSON(t, h, "POST", "/api/me/withdraw", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("withdraw: %d body=%v", code, wd)
	}
	if wd["txHash"] == "" {
		t.Fatal("withdraw sem txHash")
	}
	if wd["amount"] != "50000000000000000000" {
		t.Fatalf("amount esperado 50e18, got %v", wd["amount"])
	}

	// Saldo zera após o resgate
	code, bal2 := doJSON(t, h, "GET", "/api/me/balance", studentToken, nil)
	if code != http.StatusOK || bal2["pending"] != "0" {
		t.Fatalf("saldo apos resgate deveria ser 0, got %v", bal2)
	}

	// Historico marca o premio como resgatado
	code, rewards := doJSONArr(t, h, "GET", "/api/me/rewards", studentToken, nil)
	if code != http.StatusOK || len(rewards) != 1 {
		t.Fatalf("rewards esperado 1, got %v", rewards)
	}

	_ = teacherID
}

// TestWithdrawRejectsUnverified verifica que o resgate falha quando a carteira
// do aluno não tem identidade ERC-3643 verificada (mensagem TREX no campo error).
func TestWithdrawRejectsUnverified(t *testing.T) {
	cfg := testConfig(t)
	st := openTestStore(t, cfg.DatabaseURL)
	ctx := context.Background()

	srv := NewServer(cfg, st)
	h := srv.Routes()
	dirToken := bootstrapDiretor(t, h, "dir@unv")

	studentToken, studentID := registrarUsuario(t, h, dirToken, "Aluno", "aluno@unv", "STUDENT")
	_, loginT := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "prof@unv", "password": "senha-secreta-2"})
	_ = loginT

	user, _ := st.GetUserByEmail(ctx, "aluno@unv")
	// Carteira SEM identidade registrada (endereço aleatório)
	if err := st.LinkWallet(ctx, user.ID, "0x0000000000000000000000000000000000000001"); err != nil {
		t.Fatalf("vincular: %v", err)
	}

	// Conquistar XP e fechar ciclo para gerar saldo pendente
	code, _ := doJSON(t, h, "POST", "/api/auth/register", dirToken, map[string]any{
		"name": "Professor", "email": "prof@unv", "password": "senha-secreta-3", "role": "TEACHER",
	})
	if code != http.StatusCreated {
		t.Fatalf("cadastrar professor: %d", code)
	}
	_, loginT2 := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "prof@unv", "password": "senha-secreta-3"})
	teacherToken := loginT2["token"].(string)
	code, _ = doJSON(t, h, "POST", "/api/achievements", teacherToken, map[string]any{
		"student_id": studentID, "title": "Tarefa", "xp": 10,
	})
	if code != http.StatusCreated {
		t.Fatalf("conquista: %d", code)
	}
	code, cycle := doJSON(t, h, "POST", "/api/cycle/close", dirToken, nil)
	if code != http.StatusOK {
		t.Fatalf("ciclo: %d body=%v", code, cycle)
	}

	// Resgate deve falhar com identidade não registrada (canTransfer=false)
	code, wd := doJSON(t, h, "POST", "/api/me/withdraw", studentToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("withdraw deveria ser negado por identidade: %d body=%v", code, wd)
	}
	if wd["error"] == "" {
		t.Fatal("esperado mensagem TREX no campo error")
	}
}

// TestWithdrawConcurrent garante que duas requisições concorrentes de resgate do
// mesmo aluno não resultam em resgate duplo: exatamente uma é aprovada (200) e a
// outra é rejeitada (400 "sem saldo pendente"), serializada pelo lock por usuário.
func TestWithdrawConcurrent(t *testing.T) {
	cfg := testConfig(t)
	st := openTestStore(t, cfg.DatabaseURL)
	ctx := context.Background()

	srv := NewServer(cfg, st)
	h := srv.Routes()
	dirToken := bootstrapDiretor(t, h, "dir@concwd")

	_, teacherID := registrarUsuario(t, h, dirToken, "Professor", "prof@concwd", "TEACHER")
	studentToken, studentID := registrarUsuario(t, h, dirToken, "Aluno", "aluno@concwd", "STUDENT")
	_ = teacherID

	code, course := doJSON(t, h, "POST", "/api/courses", dirToken, map[string]any{
		"title": "Matematica", "description": "turma e2e",
	})
	if code != http.StatusCreated {
		t.Fatalf("criar turma: %d", code)
	}
	courseID := course["id"].(string)
	code, _ = doJSON(t, h, "POST", "/api/courses/"+courseID+"/enroll", dirToken, map[string]any{
		"user_id": studentID, "role": "STUDENT",
	})
	if code != http.StatusCreated {
		t.Fatalf("matricular: %d", code)
	}

	_, loginT := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "prof@concwd", "password": "senha-secreta-2"})
	teacherToken := loginT["token"].(string)
	code, _ = doJSON(t, h, "POST", "/api/achievements", teacherToken, map[string]any{
		"student_id": studentID, "course_id": courseID, "title": "Prova de Algebra", "xp": 100,
	})
	if code != http.StatusCreated {
		t.Fatalf("conquista: %d", code)
	}
	code, cycle := doJSON(t, h, "POST", "/api/cycle/close", dirToken, nil)
	if code != http.StatusOK {
		t.Fatalf("ciclo: %d body=%v", code, cycle)
	}

	user, err := st.GetUserByEmail(ctx, "aluno@concwd")
	if err != nil {
		t.Fatalf("buscar aluno: %v", err)
	}
	wallet := strings.ToLower(os.Getenv("TEST_STUDENT_WALLET"))
	if wallet == "" {
		t.Fatal("TEST_STUDENT_WALLET e obrigatorio para o E2E")
	}
	if err := st.LinkWallet(ctx, user.ID, wallet); err != nil {
		t.Fatalf("vincular carteira: %v", err)
	}
	code, bal := doJSON(t, h, "GET", "/api/me/balance", studentToken, nil)
	if code != http.StatusOK || bal["pending"] == "0" {
		t.Fatalf("saldo pendente esperado antes do resgate, got %v", bal)
	}

	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _ := doJSON(t, h, "POST", "/api/me/withdraw", studentToken, nil)
			statuses <- c
		}()
	}
	wg.Wait()
	close(statuses)

	ok, rejected := 0, 0
	for c := range statuses {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusBadRequest:
			rejected++
		default:
			t.Fatalf("status inesperado: %d", c)
		}
	}
	if ok != 1 || rejected != 1 {
		t.Fatalf("resgate concorrente deveria aprovar 1 e rejeitar 1, got ok=%d rejected=%d", ok, rejected)
	}
}
