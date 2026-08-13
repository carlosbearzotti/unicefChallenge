-- 006_gamification.sql: gamificação (XP × Moedas) e regra do Top 5.
-- O aluno ganha XP (off-chain) por conquista registrada pelo professor; apenas o
-- Top 5 do ranking recebe crédito de EDU (tokens_rewarded_balance) no fechamento
-- do ciclo, podendo sacar on-chain (grantEdu da Diretoria).

-- Flag de identidade ERC-3643 aprovada (setada pela Diretoria no onboarding).
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_verified_onchain BOOLEAN NOT NULL DEFAULT FALSE;

-- Métricas por aluno: XP do ciclo atual + saldos de token.
CREATE TABLE IF NOT EXISTS school_metrics (
    user_id                 UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    current_xp_points       BIGINT NOT NULL DEFAULT 0,
    tokens_rewarded_balance DECIMAL(18, 8) NOT NULL DEFAULT 0,
    total_tokens_withdrawn  DECIMAL(18, 8) NOT NULL DEFAULT 0,
    season                  INT NOT NULL DEFAULT 1,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Conquistas registradas pelo professor (fonte única de XP).
CREATE TABLE IF NOT EXISTS achievements_log (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    teacher_id    UUID NOT NULL REFERENCES users(id),
    student_id    UUID NOT NULL REFERENCES users(id),
    course_id     UUID REFERENCES courses(id) ON DELETE SET NULL,
    title         VARCHAR(255) NOT NULL,
    xp_awarded    BIGINT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Histórico de fechamentos de ciclo (Top 5).
CREATE TABLE IF NOT EXISTS cycle_history (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    closed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    season     INT NOT NULL,
    reset_xp   BOOLEAN NOT NULL DEFAULT TRUE,
    closed_by  UUID REFERENCES users(id),
    note       TEXT
);

-- Prêmios distribuídos em cada ciclo (vinculados ao resgate on-chain).
CREATE TABLE IF NOT EXISTS cycle_awards (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cycle_id      UUID NOT NULL REFERENCES cycle_history(id) ON DELETE CASCADE,
    student_id    UUID NOT NULL REFERENCES users(id),
    amount        DECIMAL(18, 8) NOT NULL,
    is_withdrawn  BOOLEAN NOT NULL DEFAULT FALSE,
    withdrawn_tx  VARCHAR(66),
    withdrawn_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_achievements_student ON achievements_log (student_id);
CREATE INDEX IF NOT EXISTS idx_achievements_teacher ON achievements_log (teacher_id);
CREATE INDEX IF NOT EXISTS idx_metrics_xp ON school_metrics (current_xp_points DESC);
CREATE INDEX IF NOT EXISTS idx_awards_student ON cycle_awards (student_id);
CREATE INDEX IF NOT EXISTS idx_awards_cycle ON cycle_awards (cycle_id);
