package http

import (
	"context"
	"testing"

	"educachain/backend/internal/store"
)

// openTestStore abre um banco de teste aplicando as migrations e zerando os
// dados. Espelha o testStore do pacote store para que os testes HTTP sejam
// independentes da ordem de execução dos pacotes no CI.
func openTestStore(t *testing.T, databaseURL string) *store.Store {
	t.Helper()
	st, err := store.Open(databaseURL)
	if err != nil {
		t.Fatalf("abrir store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatalf("migrar: %v", err)
	}
	if err := st.ResetData(context.Background()); err != nil {
		t.Fatalf("truncar: %v", err)
	}
	return st
}
