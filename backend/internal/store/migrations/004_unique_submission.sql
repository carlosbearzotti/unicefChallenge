-- 004_unique_submission.sql: garante uma única entrega por aluno em cada atividade.
ALTER TABLE submissions ADD CONSTRAINT submissions_unique_student_assignment UNIQUE (assignment_id, student_id);
