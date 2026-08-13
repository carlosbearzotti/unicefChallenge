-- 008_demo_seed.sql: ambiente de teste completo (demo).
-- Cria o cenario gamificado ponta-a-ponta off-chain: turmas, matriculas,
-- conquistas (XP), metricas com saldo pendente, um ciclo fechado com premios
-- (sacos e pendentes) e auditoria. As carteiras sao contas padrao do Hardhat
-- node (aluno@ e aluno2@ = studentA/studentB do deploy.js, com identidade
-- ERC-3643 registrada on-chain).
--
-- Senhas fixas (hash bcrypt) para que o seed Go (SEED_DEMO_USERS) seja
-- redundante quando esta migration estiver aplicada:
--   senha-diretor-1, senha-professor-1, senha-aluno-1
--
-- Idempotente: ON CONFLICT DO NOTHING / WHERE NOT EXISTS. Nao sobrescreve
-- dados existentes (ex.: carteira ja vinculada, conquistas ja registradas).

-- ---- Usuarios (base + extras) ----
INSERT INTO users (name, email, password_hash, role, wallet_address, is_verified_onchain)
VALUES
  ('Diretoria', 'diretor@educa.local', '$2a$10$tw7EILY6sK5SX2srOUnzBu0h96lx6qHtem0sZmL3qms9SMaweLfaO', 'DIRECTOR'::user_role, '0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266', FALSE),
  ('Professor', 'professor@educa.local', '$2a$10$ZbJDBtaK8xGtdaUMLi2H.uSPqBGZS6Dz.VAy199t9e0byanIw7noS', 'TEACHER'::user_role, NULL, FALSE),
  ('Aluno', 'aluno@educa.local', '$2a$10$jK2RWnyKTxu2O2Gb1DikG.m/tHxYyjTMVG64IBLifb/drSqhc4ek6', 'STUDENT'::user_role, '0x9965507D1a55bcC2695C58ba16FB37d819B0A4dc', TRUE),
  ('Aluno 2', 'aluno2@educa.local', '$2a$10$jK2RWnyKTxu2O2Gb1DikG.m/tHxYyjTMVG64IBLifb/drSqhc4ek6', 'STUDENT'::user_role, '0x976EA74026E726554dB657fA54763abd0C3a0aa9', TRUE),
  ('Aluno 3', 'aluno3@educa.local', '$2a$10$jK2RWnyKTxu2O2Gb1DikG.m/tHxYyjTMVG64IBLifb/drSqhc4ek6', 'STUDENT'::user_role, '0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC', FALSE),
  ('Aluno 4', 'aluno4@educa.local', '$2a$10$jK2RWnyKTxu2O2Gb1DikG.m/tHxYyjTMVG64IBLifb/drSqhc4ek6', 'STUDENT'::user_role, '0x90F79bf6EB2c4f870365E785982E1f101E93b906', FALSE),
  ('Aluno 5', 'aluno5@educa.local', '$2a$10$jK2RWnyKTxu2O2Gb1DikG.m/tHxYyjTMVG64IBLifb/drSqhc4ek6', 'STUDENT'::user_role, '0x14dC79964da2C08b23698B3D3cc7Ca32193d9955', FALSE),
  ('Aluno 6', 'aluno6@educa.local', '$2a$10$jK2RWnyKTxu2O2Gb1DikG.m/tHxYyjTMVG64IBLifb/drSqhc4ek6', 'STUDENT'::user_role, '0x23618e81E3f5cdF7f54C3d65f7FBc0aBf5B21E8f', FALSE)
ON CONFLICT (email) DO UPDATE SET
  wallet_address = COALESCE(users.wallet_address, EXCLUDED.wallet_address),
  is_verified_onchain = users.is_verified_onchain OR EXCLUDED.is_verified_onchain;

-- ---- Turmas (criadas pela Diretoria) ----
INSERT INTO courses (title, description, director_id)
SELECT 'Matemática Básica', 'Numeros, operacoes e raciocinio logico', u.id
FROM users u
WHERE u.email = 'diretor@educa.local'
  AND NOT EXISTS (SELECT 1 FROM courses WHERE title = 'Matemática Básica');

INSERT INTO courses (title, description, director_id)
SELECT 'Leitura e Alfabetização', 'Leitura e interpretacao de textos', u.id
FROM users u
WHERE u.email = 'diretor@educa.local'
  AND NOT EXISTS (SELECT 1 FROM courses WHERE title = 'Leitura e Alfabetização');

-- ---- Matriculas (professor + alunos nas turmas) ----
INSERT INTO course_enrollments (course_id, user_id, role)
SELECT c.id, u.id, 'STUDENT'::user_role
FROM courses c
JOIN users u ON u.email IN ('aluno@educa.local', 'aluno2@educa.local', 'aluno3@educa.local',
                            'aluno4@educa.local', 'aluno5@educa.local', 'aluno6@educa.local')
WHERE c.title = 'Matemática Básica'
ON CONFLICT (course_id, user_id) DO NOTHING;

INSERT INTO course_enrollments (course_id, user_id, role)
SELECT c.id, u.id, 'STUDENT'::user_role
FROM courses c
JOIN users u ON u.email IN ('aluno2@educa.local', 'aluno3@educa.local', 'aluno5@educa.local',
                            'aluno6@educa.local')
WHERE c.title = 'Leitura e Alfabetização'
ON CONFLICT (course_id, user_id) DO NOTHING;

INSERT INTO course_enrollments (course_id, user_id, role)
SELECT c.id, u.id, 'TEACHER'::user_role
FROM courses c
JOIN users u ON u.email = 'professor@educa.local'
ON CONFLICT (course_id, user_id) DO NOTHING;

-- ---- Conquistas (professor -> alunos, XP variavel) ----
INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'Prova de Algebra', 100
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno@educa.local' AND c.title = 'Matemática Básica'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'Prova de Algebra');

INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'Olimpiada de Matematica', 50
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno@educa.local' AND c.title = 'Matemática Básica'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'Olimpiada de Matematica');

INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'PISA', 80
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno2@educa.local' AND c.title = 'Matemática Básica'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'PISA');

INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'Leitura Fluente', 40
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno2@educa.local' AND c.title = 'Leitura e Alfabetização'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'Leitura Fluente');

INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'Redacao Nota 10', 90
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno3@educa.local' AND c.title = 'Leitura e Alfabetização'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'Redacao Nota 10');

INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'Desafio de Logica', 70
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno4@educa.local' AND c.title = 'Matemática Básica'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'Desafio de Logica');

INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'Projeto de Ciencias', 55
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno5@educa.local' AND c.title = 'Matemática Básica'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'Projeto de Ciencias');

INSERT INTO achievements_log (teacher_id, student_id, course_id, title, xp_awarded)
SELECT t.id, s.id, c.id, 'Leitura de Contos', 30
FROM users t, users s, courses c
WHERE t.email = 'professor@educa.local' AND s.email = 'aluno6@educa.local' AND c.title = 'Leitura e Alfabetização'
  AND NOT EXISTS (SELECT 1 FROM achievements_log al WHERE al.student_id = s.id AND al.title = 'Leitura de Contos');

-- ---- Metricas (XP do ciclo + saldo pendente) ----
-- Precisa de seed/test DB: popula apenas se ainda nao houver linha. Importante:
-- depois do primeiro fechamento de ciclo o saldo migra para cycle_awards.
INSERT INTO school_metrics (user_id, current_xp_points, tokens_rewarded_balance, total_tokens_withdrawn, season)
SELECT u.id, 150, '0.00000000', '50.00000000', 1 FROM users u WHERE u.email = 'aluno@educa.local'
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO school_metrics (user_id, current_xp_points, tokens_rewarded_balance, total_tokens_withdrawn, season)
SELECT u.id, 120, '0.00000000', '50.00000000', 1 FROM users u WHERE u.email = 'aluno2@educa.local'
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO school_metrics (user_id, current_xp_points, tokens_rewarded_balance, total_tokens_withdrawn, season)
SELECT u.id, 90, '50.00000000', '0.00000000', 1 FROM users u WHERE u.email = 'aluno3@educa.local'
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO school_metrics (user_id, current_xp_points, tokens_rewarded_balance, total_tokens_withdrawn, season)
SELECT u.id, 70, '50.00000000', '0.00000000', 1 FROM users u WHERE u.email = 'aluno4@educa.local'
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO school_metrics (user_id, current_xp_points, tokens_rewarded_balance, total_tokens_withdrawn, season)
SELECT u.id, 55, '50.00000000', '0.00000000', 1 FROM users u WHERE u.email = 'aluno5@educa.local'
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO school_metrics (user_id, current_xp_points, tokens_rewarded_balance, total_tokens_withdrawn, season)
SELECT u.id, 30, '0.00000000', '0.00000000', 1 FROM users u WHERE u.email = 'aluno6@educa.local'
ON CONFLICT (user_id) DO NOTHING;

-- ---- Ciclo fechado (season 1) com premios ----
INSERT INTO cycle_history (season, reset_xp, closed_by, note)
SELECT 1, TRUE, u.id, 'ciclo demo semeado (Top 5)'
FROM users u
WHERE u.email = 'diretor@educa.local'
ON CONFLICT (season) DO NOTHING;

-- Premios: aluno@ e aluno2@ ja resgatados; aluno3/4/5 pendentes.
INSERT INTO cycle_awards (cycle_id, student_id, amount, is_withdrawn, withdrawn_tx)
SELECT ch.id, u.id, '50.00000000', TRUE, '0x1111111111111111111111111111111111111111111111111111111111111111'
FROM cycle_history ch, users u
WHERE ch.season = 1 AND u.email = 'aluno@educa.local'
  AND NOT EXISTS (SELECT 1 FROM cycle_awards ca WHERE ca.cycle_id = ch.id AND ca.student_id = u.id);

INSERT INTO cycle_awards (cycle_id, student_id, amount, is_withdrawn, withdrawn_tx)
SELECT ch.id, u.id, '50.00000000', TRUE, '0x2222222222222222222222222222222222222222222222222222222222222222'
FROM cycle_history ch, users u
WHERE ch.season = 1 AND u.email = 'aluno2@educa.local'
  AND NOT EXISTS (SELECT 1 FROM cycle_awards ca WHERE ca.cycle_id = ch.id AND ca.student_id = u.id);

INSERT INTO cycle_awards (cycle_id, student_id, amount, is_withdrawn, withdrawn_tx)
SELECT ch.id, u.id, '50.00000000', FALSE, NULL
FROM cycle_history ch, users u
WHERE ch.season = 1 AND u.email IN ('aluno3@educa.local', 'aluno4@educa.local', 'aluno5@educa.local')
  AND NOT EXISTS (SELECT 1 FROM cycle_awards ca WHERE ca.cycle_id = ch.id AND ca.student_id = u.id);

-- ---- Auditoria ----
INSERT INTO audit (actor, action, module_id, tx_hash)
SELECT u.id, 'CONQUISTA_REGISTRADA', NULL, ''
FROM users u
WHERE u.email = 'professor@educa.local'
  AND NOT EXISTS (SELECT 1 FROM audit WHERE action = 'CONQUISTA_REGISTRADA');

INSERT INTO audit (actor, action, module_id, tx_hash)
SELECT u.id, 'CICLO_FECHADO', NULL, ''
FROM users u
WHERE u.email = 'diretor@educa.local'
  AND NOT EXISTS (SELECT 1 FROM audit WHERE action = 'CICLO_FECHADO');