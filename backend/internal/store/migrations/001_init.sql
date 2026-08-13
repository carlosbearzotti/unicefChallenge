-- 001_init.sql: schema base do backend EducaChain (Web2 mirror da cadeia).

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- desafios de login (EIP-191) com expiração
CREATE TABLE IF NOT EXISTS auth_nonces (
    address     TEXT PRIMARY KEY,
    nonce       TEXT NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL
);

-- usuários (escolas e alunos) indexados pelo endereço Ethereum
CREATE TABLE IF NOT EXISTS users (
    address     TEXT PRIMARY KEY,
    role        TEXT NOT NULL CHECK (role IN ('school', 'student')),
    name        TEXT NOT NULL,
    email       TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- módulos criados pelas escolas
CREATE TABLE IF NOT EXISTS modules (
    id          BIGSERIAL PRIMARY KEY,
    school      TEXT NOT NULL REFERENCES users(address),
    title       TEXT NOT NULL,
    teacher     TEXT,
    status      TEXT NOT NULL DEFAULT 'ATIVO',
    onchain_id  BIGINT,          -- id do módulo no EducaChain
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- matrículas de alunos em módulos
CREATE TABLE IF NOT EXISTS enrollments (
    module_id   BIGINT NOT NULL REFERENCES modules(id),
    student     TEXT NOT NULL REFERENCES users(address),
    status      TEXT NOT NULL DEFAULT 'ATIVO',
    completed_at TIMESTAMPTZ,
    PRIMARY KEY (module_id, student)
);

-- auditoria espelhada do contrato (AuditRecorded)
CREATE TABLE IF NOT EXISTS audit (
    id          BIGSERIAL PRIMARY KEY,
    actor       TEXT NOT NULL,
    action      TEXT NOT NULL,
    module_id   BIGINT,
    tx_hash     TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audit_actor ON audit (actor);
CREATE INDEX IF NOT EXISTS idx_enrollments_student ON enrollments (student);
