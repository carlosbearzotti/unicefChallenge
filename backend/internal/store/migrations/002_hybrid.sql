-- 002_hybrid.sql: migração para o modelo híbrido Web2+Web3 (Fase A).
-- A academia (turmas, atividades, notas) passa a ser gerenciada off-chain;
-- a blockchain fica responsável por identidade (ERC-3643) e liquidação de EDU.

-- Papéis do sistema (RBAC)
CREATE TYPE user_role AS ENUM ('DIRECTOR', 'TEACHER', 'STUDENT');

-- Reconstrução da tabela users: o modelo passa de carteira-como-identidade
-- (chave primária = endereço) para conta Web2 (id UUID, email/senha) com
-- vínculo opcional de carteira para identidade/liquidação on-chain.
DROP TABLE IF EXISTS enrollments;
DROP TABLE IF EXISTS modules;
DROP TABLE IF EXISTS users;

CREATE TABLE IF NOT EXISTS users (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name               VARCHAR(255) NOT NULL,
    email              VARCHAR(255) UNIQUE NOT NULL,
    password_hash      VARCHAR(255) NOT NULL,
    role               user_role NOT NULL,
    wallet_address     VARCHAR(42) UNIQUE,     -- 0x... carteira EVM vinculada
    identity_contract  VARCHAR(42),            -- endereço do ONCHAINID ERC-3643
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Disciplinas/Turmas criadas pela Diretoria
CREATE TABLE IF NOT EXISTS courses (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title       VARCHAR(255) NOT NULL,
    description TEXT,
    director_id UUID REFERENCES users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Matrículas de alunos (e professores) em turmas
CREATE TABLE IF NOT EXISTS course_enrollments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id   UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role        user_role NOT NULL DEFAULT 'STUDENT',
    enrolled_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (course_id, user_id)
);

-- Atividades criadas por professores
CREATE TABLE IF NOT EXISTS assignments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id    UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    teacher_id   UUID NOT NULL REFERENCES users(id),
    title        VARCHAR(255) NOT NULL,
    description  TEXT,
    max_tokens   DECIMAL(18, 8) NOT NULL DEFAULT 0,   -- teto de recompensa da atividade
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Entregas, avaliações e acúmulo de recompensa pendente
CREATE TABLE IF NOT EXISTS submissions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    assignment_id    UUID NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,
    student_id       UUID NOT NULL REFERENCES users(id),
    grade            DECIMAL(5, 2),                       -- 0.00 a 10.00
    teacher_feedback TEXT,
    tokens_rewarded  DECIMAL(18, 8) NOT NULL DEFAULT 0,   -- fração proporcional à nota
    is_withdrawn     BOOLEAN NOT NULL DEFAULT FALSE,      -- resgatado on-chain?
    evaluated_at     TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_course_enrollments_course ON course_enrollments (course_id);
CREATE INDEX IF NOT EXISTS idx_assignments_course ON assignments (course_id);
CREATE INDEX IF NOT EXISTS idx_submissions_student ON submissions (student_id);
CREATE INDEX IF NOT EXISTS idx_submissions_withdrawn ON submissions (is_withdrawn);
