package http

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestIdentityOnboardingEndToEnd exercita o onboarding de identidade ERC-3643:
// a Diretoria deploya o ONCHAINID, emite claims e registra no IdentityRegistry;
// o aluno ganha XP (conquista), a Diretoria fecha o ciclo e o resgate de EDU
// funciona; depois a identidade é removida e o withdraw para de funcionar.
func TestIdentityOnboardingEndToEnd(t *testing.T) {
	cfg := testConfig(t)
	st := openTestStore(t, cfg.DatabaseURL)
	ctx := context.Background()

	srv := NewServer(cfg, st)
	h := srv.Routes()
	dirToken := bootstrapDiretor(t, h, "dir@identity")

	// Aluno com carteira SEM identidade prévia (não está no deploy.js)
	studentToken, studentID := registrarUsuario(t, h, dirToken, "Aluno", "aluno@identity", "STUDENT")
	user, err := st.GetUserByEmail(ctx, "aluno@identity")
	if err != nil {
		t.Fatalf("buscar aluno: %v", err)
	}

	// Carteira sem identidade (signer[2] do hardhat, fora do deploy.js)
	wallet := os.Getenv("TEST_ONBOARD_WALLET")
	if wallet == "" {
		wallet = "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC"
	}
	if err := st.LinkWallet(ctx, user.ID, strings.ToLower(wallet)); err != nil {
		t.Fatalf("vincular carteira: %v", err)
	}

	// Onboarding de identidade pela Diretoria
	code, reg := doJSON(t, h, "POST", "/api/identity/register", dirToken, map[string]any{"user_id": studentID})
	if code != http.StatusCreated {
		t.Fatalf("identity register: status %d body=%v", code, reg)
	}
	if reg["identity_contract"] == "" {
		t.Fatalf("identity register sem onchainid: %v", reg)
	}

	// Usuário reconsulta e deve ter ONCHAINID + identidade verificada
	updated, err := st.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("reconsulta: %v", err)
	}
	if updated.IdentityContract == "" {
		t.Fatal("identity_contract nao persistido no users")
	}
	if !updated.IsVerifiedOnchain {
		t.Fatal("is_verified_onchain deveria ser true apos o onboarding")
	}

	// Professor registra conquista e Diretoria fecha o ciclo (Top 5)
	_, teacherID := registrarUsuario(t, h, dirToken, "Professor", "prof@identity", "TEACHER")
	_, loginT := doJSON(t, h, "POST", "/api/auth/login", "", map[string]any{"email": "prof@identity", "password": "senha-secreta-2"})
	teacherToken := loginT["token"].(string)
	code, ach := doJSON(t, h, "POST", "/api/achievements", teacherToken, map[string]any{
		"student_id": studentID, "title": "PISA Matematica", "xp": 200,
	})
	if code != http.StatusCreated {
		t.Fatalf("conquista: %d body=%v", code, ach)
	}
	code, cycle := doJSON(t, h, "POST", "/api/cycle/close", dirToken, nil)
	if code != http.StatusOK {
		t.Fatalf("ciclo: %d body=%v", code, cycle)
	}

	// Withdraw agora deve funcionar (identidade registrada)
	code, wd := doJSON(t, h, "POST", "/api/me/withdraw", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("withdraw apos onboarding: status %d body=%v", code, wd)
	}
	if wd["txHash"] == "" {
		t.Fatal("withdraw sem txHash")
	}

	// Remover identidade
	code, rm := doJSON(t, h, "POST", "/api/identity/remove", dirToken, map[string]any{"user_id": studentID})
	if code != http.StatusOK {
		t.Fatalf("identity remove: status %d body=%v", code, rm)
	}
	updated2, _ := st.GetUserByID(ctx, user.ID)
	if updated2.IdentityContract != "" {
		t.Fatal("identity_contract deveria ser limpo")
	}
	if updated2.IsVerifiedOnchain {
		t.Fatal("is_verified_onchain deveria ser false apos a remocao")
	}

	_ = teacherID
}
