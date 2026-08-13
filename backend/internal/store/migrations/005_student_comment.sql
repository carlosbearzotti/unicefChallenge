-- 005_student_comment.sql: comentário/feedback do aluno na entrega (escopo off-chain).
ALTER TABLE submissions ADD COLUMN IF NOT EXISTS student_comment TEXT;
