package http

import (
	"net/http"
	"testing"
)

// TestListUsersAndOnchainBalance valida as rotas de administração
// (GET /api/users com RBAC) e o saldo on-chain sem carteira vinculada.
func TestListUsersAndOnchainBalance(t *testing.T) {
	cfg := testConfig(t)
	st := openTestStore(t, cfg.DatabaseURL)

	srv := NewServer(cfg, st)
	h := srv.Routes()

	// Bootstrap + login Diretoria
	code, _ := doJSON(t, h, "POST", "/api/auth/register", "", map[string]any{
		"name": "Diretoria", "email": "dir@admin", "password": "senha-secreta-1", "role": "DIRECTOR",
	})
	if code != http.StatusCreated {
		t.Fatalf("bootstrap diretor: %d", code)
	}
	_, login := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "dir@admin", "password": "senha-secreta-1"})
	dirToken := login["token"].(string)

	// Aluno
	code, _ = doJSON(t, h, "POST", "/api/auth/register", dirToken, map[string]any{
		"name": "Aluno", "email": "aluno@admin", "password": "senha-secreta-2", "role": "STUDENT",
	})
	if code != http.StatusCreated {
		t.Fatalf("cadastrar aluno: %d", code)
	}
	_, loginS := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "aluno@admin", "password": "senha-secreta-2"})
	studentToken := loginS["token"].(string)

	// GET /api/users: apenas Diretoria
	code, _ = doJSON(t, h, "GET", "/api/users", dirToken, nil)
	if code != http.StatusOK {
		t.Fatalf("listar usuarios: status %d", code)
	}
	code, _ = doJSON(t, h, "GET", "/api/users", studentToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("estudante nao pode listar usuarios: status %d", code)
	}

	// GET /api/me/onchain-balance: estudante sem carteira -> balance 0
	code, bal := doJSON(t, h, "GET", "/api/me/onchain-balance", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("onchain balance: status %d body=%v", code, bal)
	}
	if bal["balance"] != "0" {
		t.Fatalf("saldo esperado 0, veio %v", bal["balance"])
	}
}
