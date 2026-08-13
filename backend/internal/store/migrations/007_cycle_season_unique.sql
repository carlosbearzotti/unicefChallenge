-- 007_cycle_season_unique.sql: garante uma temporada por ciclo.
-- Impede que o fechamento concorrente (cron + manual) crie dois ciclos com o
-- mesmo número e premie o Top N em duplicidade. O fechamento já é serializado
-- com pg_advisory_xact_lock no store; esta constraint é o backstop no banco.
CREATE UNIQUE INDEX IF NOT EXISTS uq_cycle_history_season ON cycle_history (season);
