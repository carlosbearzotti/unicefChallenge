# AGENTS.md

Guia de trabalho para agentes e colaboradores no repositório **EducaChain**.

## Contexto

MVP para ideathon UNICEF: infraestrutura blockchain para controle de qualidade do ensino,
certificação onchain (ERC-1155) e incentivos (token EDU ERC-20). O contrato é a fonte da verdade;
o frontend demo (`frontend/`) espelha o comportamento do contrato com um simulador 1:1.

**Modelo híbrido (Web2 + Web3):** a jornada acadêmica é **gamificada** off-chain no Postgres pelo
backend Go (`backend/`): o professor registra **conquistas** que somam **XP** ao aluno; um
**ranking** alimenta ciclos cujo **Top N é premiado com créditos de EDU** (`tokens_rewarded_balance`),
que o aluno pode **resgatar on-chain**. A blockchain segue responsável por identidade
(ERC-3643/T-REX), certificação e **liquidação de EDU** (resgate via `grantEdu` da Diretoria). O demo
onchain continua sendo um simulador 1:1 do contrato, e a aba "Plataforma" do frontend fala com a API
REST em `localhost:3000` (requer backend rodando).

## Stack

- Solidity 0.8.28 (cancun) + OpenZeppelin 5 + Hardhat 2 (toolbox 5) — testes em Mocha/Chai
- Frontend: HTML/CSS/JS puro, sem build; uso real servido em `localhost:8080` por `npm run start:frontend`.
  O simulador só pode ser criado com `window.__APP_DEMO === true` (pitch/smoke), nunca como fallback real.
- Seed local: `SEED_DEMO_USERS=true` cria, apenas se não houver DIRECTOR, as contas padrão configuráveis
  por `SEED_DIRECTOR_*`, `SEED_TEACHER_*` e `SEED_STUDENT_*`. Nunca semear em `NewServer`, para não
  interferir em testes E2E que reinicializam dados.
- **Ambiente de teste completo**: a migration `008_demo_seed.sql` semeia o cenário demo ponta-a-ponta
  (8 usuários, 2 turmas, matrículas, conquistas/XP, métricas com saldo pendente, um ciclo fechado com
  prêmios sacados e pendentes, e auditoria). Senhas fixas via hash bcrypt embutido
  (`senha-{diretor,professor,aluno}-1`) — com a 008 aplicada, `SEED_DEMO_USERS` vira redundante
  (o padrão Go só atua se não houver DIRECTOR). Idempotente (usa `ON CONFLICT DO NOTHING` /
  `WHERE NOT EXISTS`); não sobrescreve carteiras/conquistas existentes. Ao adicionar seed, mantenha
  `tx_hash` sempre como string (nunca `NULL`), pois `audit`/`ListAudit` fazem scan em string.
  Reset para ambiente limpo: `docker compose down -v` (apaga também resíduos de testes E2E).
- Backend: Go (net/http, pgx, JWT hs256, bcrypt via `golang.org/x/crypto`, go-ethereum)
- Banco: Postgres (`docker-compose.yml`), migrations em `backend/internal/store/migrations/`
- Prettier para formatação

## Comandos obrigatórios antes de finalizar qualquer tarefa

```bash
npm run compile      # compila os contratos
npm test             # 75+ testes dos contratos (obrigatório)
npm run smoke        # smoke test headless do frontend (obrigatório quando mexer no frontend)
npm run smoke:web2   # smoke test da camada Web2/Plataforma (fetch mockado, sem backend)
npm run test:gas     # opcional: relatório de gas (cross-platform)
npm run format:check # verifica formatação (rode `npm run format` se falhar)

# Backend Go
cd backend
go build -o server.exe ./cmd/server
go vet ./...
go test ./internal/...                  # unitários (relayer, auth)
# Integração (opcional, requer stack local):
$env:TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/educachain?sslmode=disable"
$env:TEST_RPC_URL="http://127.0.0.1:8545"; $env:TEST_EDUCACHAIN_ADDRESS="0x..."
$env:TEST_IDENTITY_REGISTRY_ADDRESS="0x..."; $env:TEST_EDU_TOKEN_ADDRESS="0x..."
$env:TEST_DIRECTOR_PRIVATE_KEY="0x..."; $env:TEST_STUDENT_WALLET="0x..."
go test ./internal/... -run "Withdraw|Academic"
```

## Regras do backend (não quebrar)

- Migrations SQL em `backend/internal/store/migrations/` (nome `NNN_*.sql`, aplicadas em ordem,
  registradas em `_migrations`). Se a migration falhar no meio, o `CREATE TYPE`/DDL volta atrás
  (transação do `ExecContext`); corrija a ordem de DROP antes de reiniciar.
- Autenticação: `POST /api/auth/register` (bootstrap do primeiro DIRECTOR sem token; depois só
  Diretoria autenticada cria usuários), `POST /api/auth/login` (email/senha → JWT hs256),
  `POST /api/auth/link-wallet` (nonce EIP-191 + assinatura). RBAC por role
  (DIRECTOR/TEACHER/STUDENT) via claims do JWT.
- Jornada off-chain (gamificação XP × Moedas): turmas (`/api/courses`), conquistas
  (`POST /api/achievements`, só TEACHER — título ≤ 100, `xp` > 0, soma XP do aluno), ranking
  (`GET /api/ranking`), painel do aluno (`GET /api/me/dashboard` — XP, posição, conquistas e saldo),
  fechamento de ciclo (`POST /api/cycle/close`, só DIRECTOR — premia o **Top N** em
  `tokens_rewarded_balance` e inicia nova temporada). Saldo pendente em `/api/me/balance` e
  histórico de prêmios de ciclo em `/api/me/rewards`. Config via env: `CYCLE_TOP_N` (default 5),
  `CYCLE_REWARD_PER_WINNER` (default `"50"`), `CYCLE_RESET_XP` (default `true`), `CYCLE_INTERVAL`
  (segundos; `0` desliga o cron — fechamento manual pela API).
- Painéis adicionais: `GET /api/users` (lista usuários, só DIRECTOR), `GET /api/me/onchain-balance`
  (saldo real `EduToken.balanceOf` da carteira vinculada), `POST /api/identity/register|remove`
  (onboarding ERC-3643 da Diretoria), `POST /api/token/pause|unpause` (emergência).
- Login retorna `name`, `role`, `user_id`, `email`, `wallet_address` e `token`.
- Resgate de EDU (`POST /api/me/withdraw`): valida identidade via `EduToken.canTransfer()`
  (eth_call) — diferenciando "identidade nao registrada" de "sem claim valido" — submete
  `grantEdu` **assinado pela chave da Diretoria** (relayer paga o gás, sem meta-tx) e marca os
  prêmios do ciclo (`cycle_awards`) como resgatados gravando `tx_hash` (zera
  `tokens_rewarded_balance`).
- `users` é conta Web2 (id UUID, email único, senha com hash bcrypt) com `wallet_address`
  opcional para identidade/liquidação on-chain.
- Gas do relayer: `RELAY_GAS_LIMIT=2500000` (default) fixa o limite de gas (2.5M cobre o deploy do
  ONCHAINID ~1.19M e todas as transações da Diretoria); `0` faz o relayer estimar via RPC com
  buffer de 10% (EIP-1559 `maxFee = baseFee + tip`, tip 1 gwei).
- Chave privada da Diretoria apenas no `.env`, jamais no frontend.

## Regras do contrato (não quebrar)

- Contratos:
  - `contracts/EducaChain.sol` (educação);
  - `contracts/EduToken.sol` (token ERC-20 capped, minter = EducaChain, compliance ERC-3643/T-REX);
  - `contracts/identity/` (stack ERC-3643/T-REX: `ONCHAINID` ERC-734/735, `ClaimTopicsRegistry`,
    `TrustedIssuersRegistry`, `IdentityRegistry`, `TokenSender` [timelock desativado por padrão], `TREXErrors`).
    Ao adicionar funcionalidade:
  - atualize o simulador em `frontend/app.js` (classe `Chain` + `api`) para espelhar 1:1;
  - adicione testes em `test/EducaChain.test.js` e `test/erc3643.test.js`;
  - gere a ABI novamente: `node -e "const fs=require('fs');const a=JSON.parse(fs.readFileSync('artifacts/contracts/EducaChain.sol/EducaChain.json','utf8'));fs.writeFileSync('frontend/abi.js','window.EDUCACHAIN_ABI = '+JSON.stringify(a.abi)+';')"`
  - mensagens de erro (revert) permanecem em português sem acentos.
- Regras vigentes que não podem ser quebradas:
  - participação exige `registerStudent` (responsável conhecido, máx. 3 alunos por responsável — anti-sybil);
  - avaliação apenas na janela (30 dias) após a conclusão; bônus de qualidade considera avaliações recentes (30 dias) e mínimo de 2;
  - revogação segue due process: `requestRevocation` (EM_APELO) → `appealRevocation` (7 dias) → `finalizeRevocation` (REVOGADO); `verifyCertificate` só é `true` para status ATIVO;
  - certificado expira após 365 dias (status EXPIRADO); NFT nunca é destruído;
  - tamanhos limitados: título ≤ 100, comentário ≤ 280;
  - EDU é mintado no `EduToken` (não use `mapping` de saldo no EducaChain);
  - **identidade ERC-3643 (T-REX)**: todo destinatário de EDU (mint/transfer) precisa ter identidade
    verificada (`IdentityRegistry.isVerified`) — a Diretoria (owner) registra o ONCHAINID e emite claims;
  - **chave privada da diretoria/relayer** fica apenas no `.env` (servidor/backend), jamais no frontend;
  - `TokenSender` está incluído porém **desativado por padrão** (`tokenSender = address(0)`).

## Regras do frontend

- Só se mexe em `frontend/app.js`, `frontend/index.html`, `frontend/style.css` e `frontend/abi.js`.
- O modo DEMO deve funcionar abrindo o arquivo, sem servidor e sem dependências externas.
- Toda ação sensível (escola, professor, aluno, módulo, revogação/apelo, recompensa) deve gerar
  registro de auditoria (`demo._audit` / evento `AuditRecorded`) e entrada no ledger.
- A aba "Plataforma" (Web2) é opcional: quando o backend não está em `localhost:3000`, o resto da
  demo continua 100% funcional.

## Estrutura

```
contracts/EducaChain.sol   contrato principal (fonte da verdade)
contracts/EduToken.sol     token EDU (ERC-20 capped, minter = EducaChain)
contracts/identity/        stack ERC-3643/T-REX (ONCHAINID, registries, TokenSender)
test/EducaChain.test.js    testes do contrato educacional
test/erc3643.test.js       testes de identidade/compliance ERC-3643
scripts/deploy.js          deploy local com cena demo (token + alunos)
scripts/smoke-frontend.js  smoke test do frontend (Node, sem navegador)
scripts/smoke-web2.js      smoke test da camada Web2 (fetch mockado)
scripts/test-gas.js        executa testes com gas reporter (cross-platform)
backend/                   backend Go (cmd/server, internal/{http,store,auth,relayer,web3,contracts,config})
frontend/                  SPA demo + aba Plataforma Web2 (index.html, style.css, app.js, abi.js)
docker-compose.yml         Postgres local (educachain-postgres)
.github/workflows/ci.yml   CI: compile + test (JS) + build/vet/test (Go) + smoke + smoke:web2 + format:check
docs/especificacao.md      spec de design (RBAC, schema, contratos) + gap analysis vs implementação
docs/uso-atual.md          análise funcional (o que o software faz) para reformulação
README.md                  pitch e documentação
```

## Memória de trabalho (plano de execução)

### Fase 1 — Backend Go (liquidação e conformidade)

- [x] remover código morto `handleBalance` (`academic.go`, duplica `handleBalanceV2`);
- [x] `handleWithdraw` usar `EduToken.canTransfer()` e retornar mensagem TREX exata
      (`CL_IDENTITY_NOT_REGISTERED` vs `CL_NON_VERIFIED`) no campo `error`;
- [x] `RelayGasLimit` default **2500000 fixo** (cobre o deploy do ONCHAINID ~1.19M e todas as
      transações da Diretoria; EIP-1559 `maxFee = baseFee + tip`, tip fixo 1 gwei). `0` = estimar
      gás via RPC com buffer de 10% (uso local/dev); `.env.example` documenta
      `RELAY_GAS_LIMIT=2500000`. A causa raiz do "out of gas" da Fase 3 era o decode do bytecode
      (ver Fase 3), não o limite fixo — reintroduzido e validado nos E2E.

### Fase 2 — Documentação

- [x] README: `46 → 75` testes, `53 → 57` verificações do smoke; login gate, painéis de
      identidade/pause e endpoints `GET /api/users` e `GET /api/me/onchain-balance`.

### Fase 3 — E2E de integração (requer stack local — EXECUTADA)

- [x] `docker compose up -d` (postgres:16-alpine, `educachain-postgres`) + `npx hardhat node` + `scripts/deploy.js`;
- [x] `TestIdentityOnboardingEndToEnd` e `TestWithdrawFlowEndToEnd` verdes com `TEST_*`;
- [x] causas raiz corrigidas durante a validação:
  - `ONCHAINIDBytecode()` retornava o **texto hex** (bytes ASCII) em vez do bytecode decodificado
    → deploy enviava lixo e revertia com "Transaction ran out of gas"; agora faz
    `hex.DecodeString` do `.bin` embutido (era a causa do bug, não o gas limit);
  - claims do onboarding usavam `cfg.DirectorAddress` (vazio nos testes) → `address(0)`, não
    emissor confiável → `isVerified` false; `NewServer` agora deriva o endereço da Diretoria
    da chave privada quando `DIRECTOR_ADDRESS` não está setada;
  - fees EIP-1559: `maxFee = baseFee*2` podia ficar menor que `baseFee + tip` (1 gwei) →
    transações/estimativas rejeitadas; agora `maxFee = baseFee + tip` em `signTx` e na estimativa.

### Fase 4 — Bateria final

- [x] `npm run compile`, `npm test` (75), `npm run smoke` (57), `go build/vet/test
./internal/...`, `npm run format:check` — todas verdes (Fase 3 incluiu os E2E com stack local).

### Fase 5 — Documentação vs. spec atualizada

- [x] spec de design salva em `docs/especificacao.md` (Contexto, RBAC, schema, contratos, ciclo de vida);
- [x] gap analysis spec × implementação no fim de `docs/especificacao.md` (implementação é stack
      ERC-3643/T-REX completa, mais robusta que a versão simplificada da spec);
- [x] README: novas seções "Backend híbrido", "Matriz RBAC" e "Ciclo de vida do token EDU";
- [x] AGENTS.md: `docs/especificacao.md` adicionado à Estrutura.

### Fase 6 — Gamificação (XP × Moedas) no lugar de atividades/notas

- [x] `006_gamification.sql`: `users.is_verified_onchain`, `school_metrics` (XP, saldos, season),
      `achievements_log`, `cycle_history`, `cycle_awards` (prêmios do Top N);
- [x] store/handlers novos: conquistas (XP), ranking, painel do aluno, fechamento de ciclo
      (Top N), resgate que zera `tokens_rewarded_balance` e marca `cycle_awards.is_withdrawn`;
- [x] removidos assignments/submissions/notas/comentários (store `academic.go`, handlers e testes);
- [x] frontend Web2: painel Diretor (ranking + fechar ciclo), Professor (conquistas + XP),
      Aluno (XP/posição/conquistas/saldo + resgate); `wire()`/renders alinhados ao backend;
- [x] bateria: `npm run compile`, `npm test` (75), `npm run smoke`, `go build/vet/test
./internal/...`, `npm run format:check` — todas verdes;
- [x] documentação atualizada (AGENTS.md, README, `docs/uso-atual.md`, `docs/especificacao.md`).

### Fase 7 — Modo real Web2 (fim do simulador como fallback)

- [x] **Simulador só em demo**: a aba Plataforma abre direto contra a API (`:3000`); o modo DEMO
      (`window.__APP_DEMO === true`) coexiste no mesmo `app.js` mas não é mais fallback real — login
      obrigatório, boot não seeda estado quando há backend;
- [x] **Navegação por papel (`ROLE_TABS`)**: Diretoria/Professor/Aluno com abas exclusivas; helper
      `tabsFor(role)`, auditoria só da Diretoria; smoke:web2 valida "exatamente uma aba ativa";
- [x] **Overlay de backend offline**: `showOffline()` apenas quando **não** há sessão; com sessão
      ativa vira toast (não bloqueia o painel) — testado nos dois caminhos no smoke:web2;
- [x] **Seed padrão**: `SEED_DEMO_USERS=true` cria só se não houver DIRECTOR as contas
      `diretor@educa.local`/`senha-diretor-1`, `professor@educa.local`/`senha-professor-1`,
      `aluno@educa.local`/`senha-aluno-1` (env-configurável via `SEED_DIRECTOR_*`, `SEED_TEACHER_*`,
      `SEED_STUDENT_*`); nunca semeia em `NewServer` (testes E2E) — ver atualização do README;
- [x] `/health` expõe `onchainReady` e `bootstrapOpen`; card de bootstrap oculto quando já há
      Diretoria; gating `onchainReady` em resgate/identidade/token (emergência/identidade ainda
      disponíveis offline);
- [x] servidor estático `scripts/serve-frontend.js` (`localhost:8080`), `npm run start:frontend`;
- [x] bateria: `npm run compile`, `npm test` (75), `npm run smoke` (57), `npm run smoke:web2` (23),
      `go build/vet/test ./internal/...`, `npm run format:check` — todas verdes;
- [x] README: credenciais padrão do seed, note sobre usuários E2E (`dir@concwd`) que ficam no
      Postgres local e reset via `docker compose down -v`; contagem do smoke:web2 (23).

### Pendências conhecidas

- Nenhuma pendência de Fase 3: stack local validada e E2E verdes nesta rodada.
- Nenhuma pendência de Fase 5: documentação alinhada à spec atualizada.
- Nenhuma pendência de Fase 6: gamificação coberta por testes, smoke e documentação.
  Observação: migrations `002_hybrid.sql` a `005_student_comment.sql` ainda existem e as tabelas
  `assignments`/`submissions` permanecem no banco (obsoletas, sem código ativo) — não remover a
  ordem das migrations para não quebrar `_migrations`.
