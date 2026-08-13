-- 003_withdraw.sql: coluna para rastrear a transação on-chain do resgate de EDU.
ALTER TABLE submissions ADD COLUMN IF NOT EXISTS withdrawn_tx VARCHAR(66);
