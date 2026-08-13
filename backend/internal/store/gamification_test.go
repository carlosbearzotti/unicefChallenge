package store

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
)

// testStore abre um banco de teste. Requer TEST_DATABASE_URL; pula se ausente.
func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL nao definida; pulando teste de integracao")
	}
	st, err := Open(url)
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

// TestGamificationFlow exercita XP, ranking, fechamento de ciclo (Top 5),
// reset de temporada e resgate do saldo pendente.
func TestGamificationFlow(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	dir, err := st.CreateUser(ctx, "Diretoria", "dir@g", "h", RoleDirector)
	if err != nil {
		t.Fatalf("criar diretor: %v", err)
	}
	teacher, err := st.CreateUser(ctx, "Professor", "prof@g", "h", RoleTeacher)
	if err != nil {
		t.Fatalf("criar professor: %v", err)
	}
	s1, err := st.CreateUser(ctx, "Aluno 1", "a1@g", "h", RoleStudent)
	if err != nil {
		t.Fatalf("criar aluno 1: %v", err)
	}
	s2, err := st.CreateUser(ctx, "Aluno 2", "a2@g", "h", RoleStudent)
	if err != nil {
		t.Fatalf("criar aluno 2: %v", err)
	}
	course, err := st.CreateCourse(ctx, dir.ID, "Matematica", "turma")
	if err != nil {
		t.Fatalf("criar curso: %v", err)
	}

	// XP inválido é rejeitado
	if _, err := st.RecordAchievement(ctx, teacher.ID, s1.ID, course.ID, "x", 0); err != ErrInvalidXp {
		t.Fatalf("xp zero deveria falhar, got %v", err)
	}

	// Professor registra conquistas (Aluno 1 líder, Aluno 2 com menos XP)
	if _, err := st.RecordAchievement(ctx, teacher.ID, s1.ID, course.ID, "Prova de Algebra", 100); err != nil {
		t.Fatalf("conquista s1: %v", err)
	}
	if _, err := st.RecordAchievement(ctx, teacher.ID, s1.ID, course.ID, "PISA", 50); err != nil {
		t.Fatalf("conquista s1 b: %v", err)
	}
	if _, err := st.RecordAchievement(ctx, teacher.ID, s2.ID, "", "Leitura", 30); err != nil {
		t.Fatalf("conquista s2: %v", err)
	}

	// Métricas e dashboard
	dash, err := st.StudentDashboard(ctx, s1.ID)
	if err != nil {
		t.Fatalf("dashboard: %v", err)
	}
	if dash.Metrics.CurrentXpPoints != 150 {
		t.Fatalf("xp esperado 150, got %d", dash.Metrics.CurrentXpPoints)
	}
	if dash.Position != 1 {
		t.Fatalf("posicao esperada 1, got %d", dash.Position)
	}
	if len(dash.Achievements) != 2 {
		t.Fatalf("esperado 2 conquistas, got %d", len(dash.Achievements))
	}
	if dash.Achievements[0].CourseTitle != "Matematica" {
		t.Fatalf("curso da conquista esperado Matematica, got %q", dash.Achievements[0].CourseTitle)
	}

	// Ranking
	rank, err := st.Ranking(ctx)
	if err != nil {
		t.Fatalf("ranking: %v", err)
	}
	if len(rank) != 2 {
		t.Fatalf("ranking esperado 2 alunos, got %d", len(rank))
	}
	if rank[0].UserID != s1.ID || rank[0].Xp != 150 || rank[0].Position != 1 {
		t.Fatalf("lider inesperado: %+v", rank[0])
	}

	// Fechamento do ciclo: Top 2 recebem 50 EDU; XP é zerado (temporada 1)
	res, err := st.CloseCycle(ctx, 2, "50", true, dir.ID)
	if err != nil {
		t.Fatalf("fechar ciclo: %v", err)
	}
	if len(res.Awards) != 2 {
		t.Fatalf("esperado 2 premios, got %d", len(res.Awards))
	}
	if res.Season != 1 || !res.ResetXP {
		t.Fatalf("season/reset inesperado: %+v", res)
	}

	// Saldo pendente creditado
	bal, err := st.PendingBalance(ctx, s1.ID)
	if err != nil {
		t.Fatalf("saldo pendente: %v", err)
	}
	if bal != "50.00000000" {
		t.Fatalf("saldo esperado 50.00000000, got %q", bal)
	}
	m1, err := st.Metrics(ctx, s1.ID)
	if err != nil {
		t.Fatalf("metricas s1: %v", err)
	}
	if m1.CurrentXpPoints != 0 {
		t.Fatalf("xp deveria zerar apos o ciclo, got %d", m1.CurrentXpPoints)
	}
	if m1.Season != 1 {
		t.Fatalf("season esperado 1, got %d", m1.Season)
	}

	// Resgate: zera o saldo e acumula total sacado
	amount, err := st.MarkBalanceWithdrawn(ctx, s1.ID, "0xabc")
	if err != nil {
		t.Fatalf("marcar resgatado: %v", err)
	}
	if amount != "50.00000000" {
		t.Fatalf("amount esperado 50.00000000, got %q", amount)
	}
	after, _ := st.PendingBalance(ctx, s1.ID)
	if after != "0" {
		t.Fatalf("saldo apos resgate deveria ser 0, got %q", after)
	}
	if _, err := st.MarkBalanceWithdrawn(ctx, s1.ID, "0xabc2"); err != ErrNoPendingBalance {
		t.Fatalf("resgate duplicado deveria falhar, got %v", err)
	}

	// Histórico de prêmios reflete o resgate
	rewards, err := st.ListRewards(ctx, s1.ID)
	if err != nil {
		t.Fatalf("rewards: %v", err)
	}
	if len(rewards) != 1 || !rewards[0].IsWithdrawn || rewards[0].WithdrawnTx != "0xabc" {
		t.Fatalf("historico inesperado: %+v", rewards)
	}

	// Novo ciclo incrementa a temporada
	res2, err := st.CloseCycle(ctx, 5, "50", true, dir.ID)
	if err != nil {
		t.Fatalf("fechar 2o ciclo: %v", err)
	}
	if res2.Season != 2 {
		t.Fatalf("season esperado 2, got %d", res2.Season)
	}
	season, err := st.SeasonAtual(ctx)
	if err != nil || season != 2 {
		t.Fatalf("season atual esperado 2, got %d (%v)", season, err)
	}
}

// TestCloseCycleConcurrent garante que fechamentos concorrentes de ciclo nunca
// criam temporadas duplicadas nem premiam em duplicidade (advisory lock).
func TestCloseCycleConcurrent(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	dir, err := st.CreateUser(ctx, "Diretoria", "dir@conc", "h", RoleDirector)
	if err != nil {
		t.Fatalf("criar diretor: %v", err)
	}
	teacher, err := st.CreateUser(ctx, "Professor", "prof@conc", "h", RoleTeacher)
	if err != nil {
		t.Fatalf("criar professor: %v", err)
	}
	for i := 1; i <= 4; i++ {
		u, err := st.CreateUser(ctx, fmt.Sprintf("Aluno %d", i), fmt.Sprintf("a%d@conc", i), "h", RoleStudent)
		if err != nil {
			t.Fatalf("criar aluno: %v", err)
		}
		if _, err := st.RecordAchievement(ctx, teacher.ID, u.ID, "", "xp", int64(100-i)); err != nil {
			t.Fatalf("conquista: %v", err)
		}
	}

	const n = 4
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		seasons []int
		errs    []error
	)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := st.CloseCycle(ctx, 2, "50", true, dir.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			seasons = append(seasons, res.Season)
		}()
	}
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("fechamentos concorrentes falharam: %v", errs)
	}
	if len(seasons) != n {
		t.Fatalf("esperado %d temporadas, got %v", n, seasons)
	}
	seen := map[int]bool{}
	for _, s := range seasons {
		if seen[s] {
			t.Fatalf("temporada duplicada no fechamento concorrente: %v", seasons)
		}
		seen[s] = true
	}
}
