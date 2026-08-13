package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrInvalidXp indica XP inválido na conquista.
var ErrInvalidXp = errors.New("xp deve ser maior que zero")

// ErrNoPendingBalance indica saldo zerado no resgate.
var ErrNoPendingBalance = errors.New("saldo pendente zerado")

// Achievement é uma conquista registrada pelo professor (fonte de XP).
type Achievement struct {
	ID           string    `json:"id"`
	TeacherID    string    `json:"teacher_id"`
	StudentID    string    `json:"student_id"`
	CourseID     string    `json:"course_id"`
	CourseTitle  string    `json:"course_title"`
	Title        string    `json:"title"`
	XpAwarded    int64     `json:"xp_awarded"`
	RegisteredAt time.Time `json:"registered_at"`
}

// Metrics é o painel de gamificação de um aluno (XP + saldos de token).
type Metrics struct {
	UserID                string    `json:"user_id"`
	CurrentXpPoints       int64     `json:"current_xp_points"`
	TokensRewardedBalance string    `json:"tokens_rewarded_balance"`
	TotalTokensWithdrawn  string    `json:"total_tokens_withdrawn"`
	Season                int       `json:"season"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// RankingEntry é uma posição do ranking de XP.
type RankingEntry struct {
	UserID   string `json:"user_id"`
	Name     string `json:"name"`
	Xp       int64  `json:"xp"`
	Position int    `json:"position"`
}

// CycleAward é um prêmio distribuído no fechamento de um ciclo (Top 5).
type CycleAward struct {
	ID          string    `json:"id"`
	CycleID     string    `json:"cycle_id"`
	StudentID   string    `json:"student_id"`
	StudentName string    `json:"student_name"`
	Amount      string    `json:"amount"`
	Season      int       `json:"season"`
	ClosedAt    time.Time `json:"closed_at"`
	IsWithdrawn bool      `json:"is_withdrawn"`
	WithdrawnTx string    `json:"withdrawn_tx"`
}

// CycleResult descreve o resultado do fechamento de um ciclo.
type CycleResult struct {
	CycleID string       `json:"cycle_id"`
	Season  int          `json:"season"`
	Awards  []CycleAward `json:"awards"`
	ResetXP bool         `json:"reset_xp"`
}

// StudentDashboard é o retorno agregado do painel do aluno.
type StudentDashboard struct {
	Metrics      Metrics       `json:"metrics"`
	Position     int           `json:"position"`
	RankingTotal int           `json:"ranking_total"`
	Achievements []Achievement `json:"achievements"`
}

// EnsureMetrics garante a linha de métricas de um aluno.
func (s *Store) EnsureMetrics(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO school_metrics (user_id) VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING`, userID)
	return err
}

// RecordAchievement registra uma conquista e soma XP ao aluno (transação).
func (s *Store) RecordAchievement(ctx context.Context, teacherID, studentID, courseID, title string, xp int64) (*Achievement, error) {
	if xp <= 0 {
		return nil, ErrInvalidXp
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var a Achievement
	var cid, ctitle sql.NullString
	var courseParam any
	if courseID == "" {
		courseParam = nil
	} else {
		courseParam = courseID
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, teacher_id, student_id, course_id, title, xp_awarded, registered_at`,
		teacherID, studentID, courseParam, title, xp).Scan(
		&a.ID, &a.TeacherID, &a.StudentID, &cid, &a.Title, &a.XpAwarded, &a.RegisteredAt)
	if err != nil {
		return nil, err
	}
	a.CourseID = cid.String

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO school_metrics (user_id) VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING`, studentID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE school_metrics
		SET current_xp_points = current_xp_points + $2, updated_at = now()
		WHERE user_id = $1`, studentID, xp); err != nil {
		return nil, err
	}
	if cid.Valid {
		_ = tx.QueryRowContext(ctx,
			`SELECT title FROM courses WHERE id = $1`, cid.String).Scan(&ctitle)
	}
	a.CourseTitle = ctitle.String

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &a, nil
}

// ListAchievements devolve as conquistas de um aluno (mais recentes primeiro).
func (s *Store) ListAchievements(ctx context.Context, studentID string) ([]Achievement, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT al.id, al.teacher_id, al.student_id, al.course_id, COALESCE(c.title, ''),
		       al.title, al.xp_awarded, al.registered_at
		FROM achievements_log al
		LEFT JOIN courses c ON c.id = al.course_id
		WHERE al.student_id = $1
		ORDER BY al.registered_at DESC`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Achievement
	for rows.Next() {
		var a Achievement
		var cid sql.NullString
		if err := rows.Scan(&a.ID, &a.TeacherID, &a.StudentID, &cid, &a.CourseTitle,
			&a.Title, &a.XpAwarded, &a.RegisteredAt); err != nil {
			return nil, err
		}
		a.CourseID = cid.String
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAchievementsByTeacher devolve as conquistas registradas por um professor.
func (s *Store) ListAchievementsByTeacher(ctx context.Context, teacherID string) ([]Achievement, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT al.id, al.teacher_id, al.student_id, al.course_id, COALESCE(c.title, ''),
		       al.title, al.xp_awarded, al.registered_at
		FROM achievements_log al
		LEFT JOIN courses c ON c.id = al.course_id
		WHERE al.teacher_id = $1
		ORDER BY al.registered_at DESC`, teacherID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Achievement
	for rows.Next() {
		var a Achievement
		var cid sql.NullString
		if err := rows.Scan(&a.ID, &a.TeacherID, &a.StudentID, &cid, &a.CourseTitle,
			&a.Title, &a.XpAwarded, &a.RegisteredAt); err != nil {
			return nil, err
		}
		a.CourseID = cid.String
		out = append(out, a)
	}
	return out, rows.Err()
}

// Ranking devolve os alunos ordenados por XP (posição 1 = líder).
func (s *Store) Ranking(ctx context.Context) ([]RankingEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.name, sm.current_xp_points,
		       RANK() OVER (ORDER BY sm.current_xp_points DESC)::int
		FROM school_metrics sm
		JOIN users u ON u.id = sm.user_id
		WHERE sm.current_xp_points > 0
		ORDER BY sm.current_xp_points DESC, u.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RankingEntry
	for rows.Next() {
		var e RankingEntry
		if err := rows.Scan(&e.UserID, &e.Name, &e.Xp, &e.Position); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// StudentDashboard monta o painel de um aluno (métricas + posição + conquistas).
func (s *Store) StudentDashboard(ctx context.Context, studentID string) (*StudentDashboard, error) {
	if err := s.EnsureMetrics(ctx, studentID); err != nil {
		return nil, err
	}
	m, err := s.Metrics(ctx, studentID)
	if err != nil {
		return nil, err
	}
	var position, total int
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT COUNT(*) FROM school_metrics WHERE current_xp_points > $1), 0)::int + 1,
		       (SELECT COUNT(*) FROM school_metrics WHERE current_xp_points > 0)::int`,
		m.CurrentXpPoints).Scan(&position, &total)
	if err != nil {
		return nil, err
	}
	ach, err := s.ListAchievements(ctx, studentID)
	if err != nil {
		return nil, err
	}
	return &StudentDashboard{
		Metrics:      *m,
		Position:     position,
		RankingTotal: total,
		Achievements: ach,
	}, nil
}

// Metrics devolve as métricas de gamificação de um aluno.
func (s *Store) Metrics(ctx context.Context, studentID string) (*Metrics, error) {
	var m Metrics
	var bal, withdrawn sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id, current_xp_points, tokens_rewarded_balance,
		       total_tokens_withdrawn, season, updated_at
		FROM school_metrics WHERE user_id = $1`, studentID).Scan(
		&m.UserID, &m.CurrentXpPoints, &bal, &withdrawn, &m.Season, &m.UpdatedAt)
	if err != nil {
		return nil, err
	}
	m.TokensRewardedBalance = bal.String
	m.TotalTokensWithdrawn = withdrawn.String
	return &m, nil
}

// PendingBalance devolve o saldo de EDU pendente de resgate de um aluno.
// Normaliza o zero ("0.00000000" -> "0") para a UI; valores reais mantêm a
// representação DECIMAL(18,8) do banco.
func (s *Store) PendingBalance(ctx context.Context, studentID string) (string, error) {
	var bal sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT tokens_rewarded_balance FROM school_metrics WHERE user_id = $1`, studentID).Scan(&bal)
	if errors.Is(err, sql.ErrNoRows) {
		return "0", nil
	}
	if err != nil {
		return "", err
	}
	if !bal.Valid {
		return "0", nil
	}
	if isZeroDecimal(bal.String) {
		return "0", nil
	}
	return bal.String, nil
}

// isZeroDecimal verifica se a string decimal representa o valor zero.
func isZeroDecimal(s string) bool {
	for _, c := range s {
		if c >= '1' && c <= '9' {
			return false
		}
	}
	return true
}

// CloseCycle fecha um ciclo: credita o Top N em tokens_rewarded_balance e,
// se resetXP, zera o XP iniciando nova temporada.
func (s *Store) CloseCycle(ctx context.Context, topN int, rewardPerWinner string, resetXP bool, closedBy string) (*CycleResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Serializa o fechamento de ciclo (cron + manual) para nunca criar duas
	// temporadas com o mesmo número nem premiar o Top N em duplicidade.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(201)`); err != nil {
		return nil, err
	}

	var season int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(season), 0) + 1 FROM cycle_history`).Scan(&season); err != nil {
		return nil, err
	}

	var cycleID string
	var closedByParam any
	if closedBy == "" {
		closedByParam = nil
	} else {
		closedByParam = closedBy
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO cycle_history (season, reset_xp, closed_by)
		VALUES ($1, $2, $3)
		RETURNING id`, season, resetXP, closedByParam).Scan(&cycleID); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT user_id FROM school_metrics
		WHERE current_xp_points > 0
		ORDER BY current_xp_points DESC, updated_at ASC
		LIMIT $1`, topN)
	if err != nil {
		return nil, err
	}
	var winners []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return nil, err
		}
		winners = append(winners, uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	res := &CycleResult{CycleID: cycleID, Season: season, ResetXP: resetXP}
	for _, uid := range winners {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO cycle_awards (cycle_id, student_id, amount)
			VALUES ($1, $2, $3)`, cycleID, uid, rewardPerWinner); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE school_metrics
			SET tokens_rewarded_balance = tokens_rewarded_balance + $2, updated_at = now()
			WHERE user_id = $1`, uid, rewardPerWinner); err != nil {
			return nil, err
		}
		res.Awards = append(res.Awards, CycleAward{StudentID: uid, Amount: rewardPerWinner, Season: season})
	}

	// Nova temporada: zera o XP de todos e avança o season registrado.
	resetSQL := `UPDATE school_metrics SET season = $1, updated_at = now()`
	if resetXP {
		resetSQL = `UPDATE school_metrics SET season = $1, current_xp_points = 0, updated_at = now()`
	}
	if _, err := tx.ExecContext(ctx, resetSQL, season); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return res, nil
}

// MarkBalanceWithdrawn zera o saldo pendente do aluno, acumula em
// total_tokens_withdrawn e registra o tx_hash nos prêmios não resgatados.
func (s *Store) MarkBalanceWithdrawn(ctx context.Context, studentID, txHash string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var bal sql.NullString
	if err := tx.QueryRowContext(ctx, `
		SELECT tokens_rewarded_balance FROM school_metrics WHERE user_id = $1 FOR UPDATE`, studentID).Scan(&bal); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNoPendingBalance
		}
		return "", err
	}
	amount := bal.String
	if !bal.Valid || bal.String == "0" || bal.String == "0.00000000" {
		return "", ErrNoPendingBalance
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE school_metrics
		SET tokens_rewarded_balance = 0,
		    total_tokens_withdrawn = total_tokens_withdrawn + $2,
		    updated_at = now()
		WHERE user_id = $1`, studentID, amount); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE cycle_awards
		SET is_withdrawn = TRUE, withdrawn_tx = $2, withdrawn_at = now()
		WHERE student_id = $1 AND is_withdrawn = FALSE`, studentID, txHash); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return amount, nil
}

// ListRewards devolve o histórico de prêmios de ciclo do aluno (sacos e pendentes).
func (s *Store) ListRewards(ctx context.Context, studentID string) ([]CycleAward, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT ca.id, ca.cycle_id, ca.student_id, COALESCE(u.name, ''), ca.amount,
		       ch.season, ch.closed_at, ca.is_withdrawn, COALESCE(ca.withdrawn_tx, '')
		FROM cycle_awards ca
		JOIN cycle_history ch ON ch.id = ca.cycle_id
		LEFT JOIN users u ON u.id = ca.student_id
		WHERE ca.student_id = $1
		ORDER BY ch.closed_at DESC`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CycleAward
	for rows.Next() {
		var a CycleAward
		if err := rows.Scan(&a.ID, &a.CycleID, &a.StudentID, &a.StudentName, &a.Amount,
			&a.Season, &a.ClosedAt, &a.IsWithdrawn, &a.WithdrawnTx); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SeasonAtual devolve o número da temporada vigente.
func (s *Store) SeasonAtual(ctx context.Context) (int, error) {
	var season int
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(season), 1) FROM cycle_history`).Scan(&season)
	return season, err
}
