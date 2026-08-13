package auth

import (
	"testing"
	"time"
)

const ttl = time.Hour

func TestPasswordHashAndCheck(t *testing.T) {
	hash, err := HashPassword("senha-forte-123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "" || hash == "senha-forte-123" {
		t.Fatal("hash nao deve ser vazio nem a senha em claro")
	}
	if !CheckPassword(hash, "senha-forte-123") {
		t.Fatal("CheckPassword deveria aceitar a senha correta")
	}
	if CheckPassword(hash, "senha-errada") {
		t.Fatal("CheckPassword nao deveria aceitar senha incorreta")
	}
}

func TestIssueParseRoundTrip(t *testing.T) {
	srv := NewService("segredo-teste", ttl)
	token, err := srv.Issue("user-1", "0xabc", "STUDENT", "nonce")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	claims, err := srv.Parse(token)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if claims.UserID != "user-1" || claims.Role != "STUDENT" || claims.Address != "0xabc" {
		t.Fatalf("claims divergiram: %+v", claims)
	}
}

func TestParseRejectsWrongSecret(t *testing.T) {
	srv := NewService("segredo-teste", ttl)
	token, err := srv.Issue("user-1", "0xabc", "STUDENT", "")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	other := NewService("segredo-diferente", ttl)
	if _, err := other.Parse(token); err == nil {
		t.Fatal("Parse deveria rejeitar token assinado com outro segredo")
	}
}
