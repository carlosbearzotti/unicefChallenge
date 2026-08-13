# EducaChain

### Blockchain como infraestrutura social: controle de qualidade do ensino, certificação onchain e incentivos à melhoria da formação dos alunos.

**Eventos confiáveis. Certificação verificável. Incentivos automáticos.**

> Projeto para ideathon UNICEF · 18–24 anos, sem experiência prévia · 100% online e gratuito

---

## Resumo executivo

O **EducaChain** é uma infraestrutura blockchain para a educação. Ela conecta plataforma,
escolas, professores e alunos em um registro público onde:

- cada **módulo concluído** vira um **certificado NFT (ERC-1155)** com metadados imutáveis;
- cada **avaliação de qualidade** (1 a 5) é gravada de forma indelével e gera uma **nota pública do professor**;
- cada **conclusão** paga **incentivos EDU** — um token **ERC-20 real**, com teto de emissão e cunhagem restrita ao contrato — e módulos bem avaliados pagam **bônus**;
- a participação exige **identidade**: o aluno só atua após ser registrado sob um **responsável**, com limite anti-sybil;
- toda **ação sensível** (escola, professor, aluno, módulo, revogação, recompensa) fica em um **log de auditoria onchain**;
- a **revogação de certificado segue due process**: solicitação → janela de apelo → finalização, e o certificado nunca é apagado — apenas muda de status.

Diferente de um sistema de banco de dados central, aqui não há como apagar nota, forjar diploma
ou esconder a qualidade de um professor: **o contrato é a fonte da verdade** e qualquer pessoa
pode verificar um certificado sem pedir permissão.

## O problema que o produto resolve

Diplomas e notas hoje vivem em sistemas fragmentados, muitas vezes com retenção precária e
verificação burocrática. O aluno não possui sua conquista; a instituição é o único guardião.

| Dor operacional                  | Como o EducaChain responde                                     |
| -------------------------------- | -------------------------------------------------------------- |
| Diploma difícil de verificar     | `verifyCertificate()` confirma em segundos, sem intermediários |
| Nota/alterações retroatativas    | Avaliações e certificados são imutáveis onchain                |
| Incentivo a estudar é abstrato   | Conclusão paga EDU (ERC-20) de forma autoexecutável            |
| Qualidade do ensino não é medida | Nota média do professor é pública e rastreável por módulo      |
| Fraude / contas falsas           | Aluno registrado com responsável + limite anti-sybil           |
| Fraude em certificados           | Due process: revogação passa por apelo e fica auditada         |
| Ações administrativas opacas     | `AuditLog` onchain de todo ato sensível                        |

## Entregas já realizadas

### Contrato (fonte da verdade)

| Entrega                       | Status    | Evidência                                                        |
| ----------------------------- | --------- | ---------------------------------------------------------------- |
| Certificação onchain ERC-1155 | Concluído | `completeModule()` emite NFT + metadados onchain                 |
| Controle de qualidade         | Concluído | `assessQuality(1..5)`, `getTeacherQuality()`, `getModuleStats()` |
| Token EDU (ERC-20 real)       | Concluído | `EduToken.sol` com teto de emissão e mint restrito               |
| Bônus por qualidade           | Concluído | média ≥ 4 com ≥ 2 avaliações **recentes** (janela de 30 dias)    |
| Identidade e anti-sybil       | Concluído | `registerStudent()` com responsável e limite por responsável     |
| Janelas temporais             | Concluído | avaliação após conclusão, validade do certificado, apelo         |
| Due process de revogação      | Concluído | status `EM_APELO` → apelo/finalização → `REVOGADO`/`EXPIRADO`    |
| Auditoria onchain             | Concluído | `audit[]` + evento `AuditRecorded` em ações sensíveis            |
| Transparência                 | Concluído | eventos públicos + consultas `view` abertas                      |

### Frontend demo (simulação 1:1 do contrato)

| Entrega                                    | Status    | Evidência                                      |
| ------------------------------------------ | --------- | ---------------------------------------------- |
| Dashboard com métricas da rede             | Concluído | `frontend/app.js` `renderDashboard()`          |
| Gestão (escola, professor, aluno, módulos) | Concluído | abas + permissões por papel                    |
| Identidade (registro de aluno)             | Concluído | formulário de aluno + responsável + anti-sybil |
| Minha Trilha (matrícula → conclusão)       | Concluído | fluxo completo com toast de recompensa/bônus   |
| Qualidade (avaliação 1–5)                  | Concluído | formulário + lista imutável                    |
| Certificados (verificar + due process)     | Concluído | badges ATIVO/EM APELO/REVOGADO/EXPIRADO        |
| Incentivos EDU (saldo + transferir)        | Concluído | explicação das regras de recompensa            |
| Auditoria onchain                          | Concluído | aba dedicada com ações sensíveis               |
| Ledger público                             | Concluído | rastreabilidade de todos os eventos            |

> **Nota:** o frontend roda em **MODO DEMO** (simulador offline que espelha 1:1 o contrato) e
> também possui a aba **"Plataforma"** que fala com o backend Go (`localhost:3000`): lá a jornada
> acadêmica é **gamificada** off-chain no Postgres — o professor registra **conquistas** que somam
> **XP** ao aluno, um **ranking** premia o **Top 5** de cada ciclo com créditos de EDU, e o **resgate**
> é liquidado on-chain pela Diretoria via `grantEdu` (identidade ERC-3643). O contrato permanece a
> fonte da verdade para identidade, certificação e liquidação de incentivos.

### Backend híbrido (Web2 + Web3)

| Entrega                                       | Status    | Evidência                                                        |
| --------------------------------------------- | --------- | ---------------------------------------------------------------- |
| Login Web2 (JWT hs256 + bcrypt) e RBAC        | Concluído | `POST /api/auth/register\|login`, roles DIRECTOR/TEACHER/STUDENT |
| Vínculo de carteira Web3                      | Concluído | `POST /api/auth/link-wallet` (nonce EIP-191 + assinatura)        |
| Jornada acadêmica off-chain (gamificação)     | Concluído | conquistas (XP), ranking, ciclos e prêmios Top N no Postgres     |
| Saldo pendente e histórico de recompensas     | Concluído | `GET /api/me/balance`, `GET /api/me/rewards`                     |
| Onboarding de identidade ERC-3643 (Diretoria) | Concluído | `POST /api/identity/register\|remove` (ONCHAINID + claims)       |
| Liquidação de EDU via relayer                 | Concluído | `POST /api/me/withdraw` → `grantEdu` + `tx_hash`                 |
| Painel de usuários e saldo on-chain real      | Concluído | `GET /api/users`, `GET /api/me/onchain-balance`                  |
| Pausa de emergência do token                  | Concluído | `POST /api/token/pause\|unpause`                                 |
| Auditoria on-chain dos resgates               | Concluído | `GET /api/audit` + evento `AuditRecorded`                        |

### Matriz RBAC (off-chain × on-chain)

| Papel     | Escopo off-chain (Postgres/backend)                                                         | Escopo on-chain (contratos)                                                      |
| --------- | ------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| Diretoria | Gestão total de usuários, criação de turmas, fechamento de ciclo (Top 5) e moderação        | IdentityRegistry (onboarding/remoção ERC-3643), `grantEdu` (mint), pause/unpause |
| Professor | Registro de conquistas que somam XP ao aluno (gera ranking)                                 | Nenhuma ação direta                                                              |
| Aluno     | Painel gamificado (XP, posição, conquistas), saldo pendente, resgate e histórico de prêmios | Consulta de saldo on-chain e resgate (withdraw) via relayer                      |

### Ciclo de vida do token EDU

1. **Onboarding (identidade):** a Diretoria registra o aluno e, via `POST /api/identity/register`,
   faz o deploy do ONCHAINID, emite os claims (ALUNO_ATIVO, APROVADO_KYC) e registra a carteira no
   `IdentityRegistry` — habilitando o aluno a receber EDU.
2. **Gamificação (jornada off-chain):** o Professor registra **conquistas** para os alunos, que
   somam **XP**; um **ranking** alimenta os ciclos. No fechamento do ciclo (manual ou por cron), o
   **Top N** (padrão 5) recebe crédito de EDU em `tokens_rewarded_balance`.
3. **Resgate:** o aluno solicita `POST /api/me/withdraw`; o backend valida identidade via
   `EduToken.canTransfer()` (eth_call) e confere `tokens_rewarded_balance > 0`.
4. **Liquidação via relayer:** a Diretoria assina `grantEdu(aluno, valor)` no `EducaChain` (minter
   do token); a instituição cobre o gás; os prêmios do ciclo (`cycle_awards`) são marcados
   `is_withdrawn = TRUE` com o `tx_hash` registrado na auditoria.

> A especificação completa (design) e a comparação com a implementação real estão em
> [`docs/especificacao.md`](docs/especificacao.md).

## Como funciona

```
+----------------+        +---------------------------+        +----------------------+
|  Escola        | ---->  |        EDUCA CHAIN        |  <---  |  Aluno(a)            |
|  registra      |        |  EducaChain.sol           |        |  - se registra (res- |
|  professores,  |        |  + EduToken.sol (ERC-20)  |        |    ponsável/anti-sybil|
|  módulos       |        |  (registro público/inalterável)    |  - matricula         |
+----------------+        +---------------------------+        |  - conclui módulo     |
                                                                  - avalia qualidade   |
                                                                  - recebe EDU         |
```

Fluxo completo:

```
Plataforma cadastra Escola
  -> Escola registra Professor
  -> Escola cria Módulo
  -> Aluno se registra sob um Responsável (anti-sybil)
  -> Aluno se matricula
  -> Aluno conclui -> certificado NFT + EDU (bônus se o módulo tem nota recente alta)
  -> Aluno avalia qualidade (1-5) dentro da janela -> nota pública do professor
  -> Escola pode solicitar revogação -> certificado EM APELO
      -> Aluno/responsável pode apelar (7 dias) -> volta a ATIVO
      -> sem apelo, revogação é finalizada -> REVOGADO (auditado)
  -> Certificado com mais de 365 dias -> EXPIRADO
```

### Modelo híbrido (Web2 + Web3) — jornada acadêmica e liquidação de EDU

A demo em escala exige mais do que um simulador: a jornada acadêmica passa a ser gerenciada
off-chain (escala e custo), enquanto a blockchain segue como fonte da verdade para o que não pode
ser adulterado — identidade (ERC-3643/T-REX), certificação e **liquidação de EDU**.

```
+--------------------------------------------------------------+
|  Frontend  frontend/index.html (demo onchain + aba Plataforma)|
+--------------------------------------------------------------+
   |   aba "Plataforma" (fetch /api)        |  demo (simulador 1:1)
   v                                        v
+----------------------+            +---------------------+
|  Backend Go (:3000)  |            |  Contratos (Hardhat)|
|  - auth JWT + bcrypt |            |  - EducaChain.sol   |
|  - gamificação XP    |            |  - EduToken.sol     |
|    (Postgres)        |            |  - stack ERC-3643   |
|  - relayer (chave da |            +---------------------+
|    Diretoria)        |
+----------------------+
```

**Fluxo de resgate de EDU** (`POST /api/me/withdraw`):

1. O aluno acumula crédito pendente `tokens_rewarded_balance` no fechamento do ciclo (Top 5) off-chain;
2. O backend valida a identidade ERC-3643 via `EduToken.canTransfer()` (eth_call) — distinguindo
   **"identidade nao registrada"** de **"sem claim valido"** e devolvendo a mensagem T-REX exata;
3. A Diretoria (owner) submete `grantEdu(aluno, valor)` — o relayer paga o gás com a chave do `.env`;
4. Os prêmios do ciclo (`cycle_awards`) são marcados `is_withdrawn = TRUE` gravando o `tx_hash` na
   auditoria e `tokens_rewarded_balance` é zerado.

## Arquitetura

### Arquitetura em camadas

```
+---------------------------------------------+
|  UI demo  (frontend/index.html + app.js)    |
|  + aba Plataforma (Web2, fetch /api)        |
+---------------------------------------------+
|  api (app.js)  simulador 1:1 do contrato    |
+---------------------------------------------+
|  Backend Go (auth, jornada off-chain,       |
|  relayer de EDU)   backend/                 |
+---------------------------------------------+
|  Contratos  EducaChain.sol + EduToken.sol   |
|  + stack ERC-3643/T-REX                     |
+---------------------------------------------+
|  Rede: Hardhat local / rede pública          |
|  Banco: Postgres (docker-compose.yml)       |
+---------------------------------------------+
```

### Funcionalidades do contrato

| Função                                                                                         | Acesso                    | Finalidade                                     |
| ---------------------------------------------------------------------------------------------- | ------------------------- | ---------------------------------------------- |
| `addSchool` / `removeSchool`                                                                   | Owner                     | gerir escolas                                  |
| `registerTeacher` / `deactivateTeacher`                                                        | Escola                    | gerir professores (desativa módulos)           |
| `registerStudent`                                                                              | Qualquer carteira         | identidade do aluno + responsável (anti-sybil) |
| `createModule` / `setModuleActive`                                                             | Escola (criadora)         | gerir trilhas (título com limite de tamanho)   |
| `enroll`                                                                                       | Aluno registrado          | matrícula                                      |
| `completeModule`                                                                               | Aluno registrado          | certificado + EDU (+ bônus por nota recente)   |
| `assessQuality`                                                                                | Aluno concluinte (janela) | avaliação imutável 1–5                         |
| `requestRevocation` / `appealRevocation` / `finalizeRevocation`                                | Escola / Aluno            | due process de revogação                       |
| `grantEdu` / `setReward*` / `setBonus*`                                                        | Owner                     | parâmetros e faucet                            |
| `getTeacherQuality`, `getModuleStats`, `getCertificateStatus`, `verifyCertificate`, `getAudit` | público                   | transparência                                  |

Os status do certificado (`getCertificateStatus`) são: `0` inexistente, `1` ativo, `2` revogado,
`3` em apelo, `4` expirado. `verifyCertificate()` só é `true` para status **ativo**.

## Segurança e integridade

| Controle           | Implementação                                                                                           |
| ------------------ | ------------------------------------------------------------------------------------------------------- |
| Imutabilidade      | todos os registros onchain; nada é apagado                                                              |
| Due process        | revogação com janela de apelo (7 dias) antes de se tornar definitiva                                    |
| Anti-sybil         | aluno precisa de responsável conhecido (máx. 3 alunos)                                                  |
| Janelas temporais  | avaliação até 30 dias após conclusão; bônus por avaliações recentes; validade do certificado (365 dias) |
| Auditoria          | `AuditLog` onchain para ações sensíveis                                                                 |
| Perfis separados   | Owner / Escola / Professor / Aluno por permissão                                                        |
| Limites de entrada | título (100) e comentário (280) com tamanho máximo                                                      |
| Revert strings     | mensagens de erro claras em português sem acentos                                                       |
| Padrões auditados  | OpenZeppelin (ERC-1155, ERC-20, Ownable), otimizador habilitado                                         |

## Como rodar

Pré-requisito: [Node.js](https://nodejs.org) 18+.

```bash
# instalar dependências
npm install

# compilar e testar o contrato (75 testes)
npm run compile
npm test

# relatório de gas do contrato
npm run test:gas

# smoke test do frontend (Node, sem navegador — 57 verificações)
npm run smoke

# smoke test da camada Web2/Plataforma (fetch mockado — 14 verificações)
npm run smoke:web2

# demo: abra frontend/index.html direto no navegador (funciona offline)
```

### Modo DEMO (explícito, para pitch e smoke)

O produto abre em modo real e requer o backend. O simulador 1:1 é isolado para pitch e testes pela
flag `window.__APP_DEMO = true`; assim, o uso real não cria seed nem escreve estado demo no
`localStorage`.

### Backend Web2 + liquidação de EDU

Pré-requisitos: [Go](https://go.dev) 1.26+, Postgres (via `docker-compose.yml`).

```bash
docker compose up -d                        # Postgres local (educachain-postgres)

# stack onchain local (para o resgate real de EDU)
npx hardhat node                            # rede local
npx hardhat run scripts/deploy.js --network localhost   # deploy (EduToken + EducaChain + identidade)

# backend
cd backend
Copy-Item .env.example .env                 # preencha DIRECTOR_PRIVATE_KEY e endereços
go build -o server.exe ./cmd/server
.\server.exe                                # API REST em :3000
```

O relayer usa um **limite fixo de gás de 2.5M** (`RELAY_GAS_LIMIT=2500000` no `.env`): cobre o
deploy do ONCHAINID (~1.19M) e todas as transações da Diretoria (`grantEdu`, `addClaim`,
`registerIdentity`, `pause/unpause`). Para uso local/dev, `RELAY_GAS_LIMIT=0` faz o relayer
**estimar o gás via RPC** com buffer de 10% (EIP-1559 `maxFee = baseFee + tip`).

Com o backend no ar, a aba **"Plataforma"** do frontend abre um **portal de login** (gate) com
bootstrap da Diretoria e login por email/senha. Autenticado, o painel é filtrado por papel e a barra
mostra somente as abas permitidas:

| Papel     | Abas no modo real                                               |
| --------- | --------------------------------------------------------------- |
| Diretoria | Visão geral, Turmas, Usuários, Identidade, Token EDU, Auditoria |
| Professor | Conquistas, Turmas, Alunos                                      |
| Aluno     | Meu painel, Resgatar EDU                                        |

- **Diretoria**: cria usuários e turmas; vê o **ranking de XP** e **fecha ciclos** (Top 5 premiado
  com créditos de EDU, novo ciclo começa); **onboarding de identidade ERC-3643** de alunos
  (`POST /api/identity/register` — deploy do ONCHAINID + claims + registro) e revogação
  (`remove`); **pausa/retomada de emergência** do token (`POST /api/token/pause|unpause`);
  lista usuários (`GET /api/users`).
- **Professor**: registra **conquistas** para os alunos (`POST /api/achievements` — título ≤ 100,
  `xp` > 0), que somam XP e alimentam o ranking; vê o próprio histórico (`GET /api/achievements`).
- **Aluno**: painel gamificado (`GET /api/me/dashboard` — XP, posição, conquistas, saldo),
  histórico de prêmios de ciclo (`GET /api/me/rewards`), vê o **saldo on-chain real** da carteira
  (`GET /api/me/onchain-balance`) e **resgata EDU** (`POST /api/me/withdraw`) — identidade
  ERC-3643 verificada via `canTransfer` → `grantEdu` da Diretoria → `tx_hash` na auditoria.

### Deploy local do contrato

```bash
npx hardhat node                              # rede local
npx hardhat run scripts/deploy.js --network localhost   # deploy (EduToken + EducaChain)
```

### Stack local completa (teste manual)

Ordem de subida (5 terminais separados):

```bash
# 1. Postgres
docker compose up -d

# 2. Rede local + deploy (anote os endereços impressos)
npx hardhat node
npx hardhat run scripts/deploy.js --network localhost

# 3. Backend (preencha backend/.env com DIRECTOR_PRIVATE_KEY e os endereços do deploy)
cd backend
Copy-Item .env.example .env
go build -o server.exe ./cmd/server
.\server.exe                                # API REST em :3000

# 4. Frontend (serve em :8080 — usa WEB2_API_BASE=http://localhost:3000 via index.html)
npm run start:frontend
```

Acesse **http://localhost:8080**. `GET /health` informa também `onchainReady`; se RPC, EduToken ou
IdentityRegistry não estiverem prontos, resgate, identidade e pause/unpause ficam desabilitados,
enquanto a operação off-chain permanece disponível.

Em ambiente local, o backend cria uma vez os usuários padrão quando ainda não existe Diretoria
(`SEED_DEMO_USERS=true`). As credenciais podem ser alteradas por variáveis `SEED_*` no `.env`:

| Papel     | Email                   | Senha padrão        |
| --------- | ----------------------- | ------------------- |
| Diretoria | `diretor@educa.local`   | `senha-diretor-1`   |
| Professor | `professor@educa.local` | `senha-professor-1` |
| Aluno     | `aluno@educa.local`     | `senha-aluno-1`     |

A migration `008_demo_seed.sql` semeia um **ambiente de teste completo** (idempotente): além das 3
contas acima, cria `aluno2@`…`aluno6@educa.local` (mesma senha `senha-aluno-1`), com carteiras das
contas padrão do Hardhat; `aluno@` e `aluno2@` (studentA/studentB do `deploy.js`) já com identidade
ERC-3643 verified. Inclui 2 turmas, matrículas, conquistas/XP (ranking com 6 alunos), métricas com
saldo pendente (aluno3/4/5 com 50 EDU), um ciclo fechado com prêmios (aluno@ e aluno2@ sacados) e
auditoria. Com a 008 aplicada, `SEED_DEMO_USERS` vira redundante (o Go só atua se não houver
Diretoria). Para recriar o ambiente limpo: `docker compose down -v`.

O RPC é obrigatório para o backend iniciar. Se a rede EVM cair depois do boot, `/health` passa a
reportar `onchainReady: false` e apenas as ações onchain são degradadas.

> **Importante:** o `npx hardhat node` é efêmero — ao reiniciá-lo, os endereços mudam. Após
> reiniciar o node, rode o `deploy` de novo e **atualize os endereços no `backend/.env`** antes
> de subir o backend. O CORS do backend libera `http://localhost:8080` (desenvolvimento local).

## Capturas de tela

Ilustrações do fluxo real (Plataforma Web2 em `localhost:8080`, backend em `:3000`):

| Tela                    | Imagem                                                   |
| ----------------------- | -------------------------------------------------------- |
| Login                   | ![Login](docs/images/TelaLogin.jpg)                      |
| Aluno — Meu Painel      | ![MeuPainel](docs/images/TelaAluno/MeuPainel.jpg)        |
| Aluno — Resgatar EDU    | ![Resgatar](docs/images/TelaAluno/Resgatar.jpg)          |
| Professor — Conquistas  | ![Conquistas](docs/images/TelaProfessor/Conquistas.jpg)  |
| Diretoria — Visão Geral | ![VisaoGeral](docs/images/TelasDiretoria/VisaoGeral.jpg) |
| Diretoria — Turmas      | ![Turmas](docs/images/TelasDiretoria/Turmas.jpg)         |
| Diretoria — Usuários    | ![Users](docs/images/TelasDiretoria/Users.jpg)           |
| Diretoria — Identidade  | ![Identidade](docs/images/TelasDiretoria/Identidade.jpg) |
| Diretoria — Token EDU   | ![Token](docs/images/TelasDiretoria/Token.jpg)           |
| Diretoria — Auditoria   | ![Auditoria](docs/images/TelasDiretoria/Auditoria.jpg)   |

## Roteiro de demo (pitch)

1. **Plataforma** cadastra a escola.
2. **Escola** registra o(a) professor(a) e cria o módulo _"Matemática Básica"_.
3. **Alunos** são registrados sob um responsável (identidade + anti-sybil).
4. **Aluno(a) A** se matricula, conclui → certificado NFT + 10 EDU.
5. **Aluno(a) A** avalia a qualidade (5/5) dentro da janela → nota pública do professor.
6. **Aluno(a) B** conclui o mesmo módulo (nota recente alta) → recebe **bônus de qualidade**.
7. **Dashboard** mostra média do professor e EDU em circulação; **Certificados** verifica qualquer diploma (ATIVO/EM APELO/REVOGADO/EXPIRADO).
8. **Escola** solicita revogação → certificado **EM APELO**; **Aluno** apela dentro de 7 dias → volta a **ATIVO**; sem apelo, revogação é finalizada → **REVOGADO** e fica na **Auditoria onchain**.
9. **Aluno(a) B** transfere EDU (token ERC-20 utilizável) e o **Ledger Público** mostra tudo.

## Por que blockchain aqui (e não um banco de dados)?

- **Imutabilidade**: nota, certificado, recompensa e auditoria não podem ser adulterados.
- **Transparência**: qualquer pessoa verifica um diploma ou a qualidade de um professor.
- **Incentivos autoexecutáveis**: a recompensa sai do contrato quando o módulo é concluído.
- **Soberania do aluno**: o certificado pertence à carteira do aluno, não à instituição.
- **Sem fronteiras e gratuito no demo**: abre no navegador, sem servidor.

## Validação executada

| Comando                  | Resultado                                                                |
| ------------------------ | ------------------------------------------------------------------------ |
| `npm run compile`        | `EducaChain.sol` + `EduToken.sol` compilados (evm cancun, otimizador on) |
| `npm test`               | **75 testes passando** (educacional, ERC-3643/T-REX, meta-tx)            |
| `npm run smoke`          | **57 verificações** do fluxo completo no simulador                       |
| `npm run smoke:web2`     | **23 verificações** dos renders Web2 (abas por papel, offline, 401)      |
| `npm run test:gas`       | relatório de gas: deploy EducaChain ~4,28M gas                           |
| `npm run format:check`   | Prettier sem divergências                                                |
| `go test ./internal/...` | unitários do backend Go (auth, relayer, store acadêmico/gamificação)     |
| E2E withdraw (opcional)  | fluxo completo de resgate de EDU contra o stack Hardhat local            |
| CI (GitHub Actions)      | compile + test (JS) + build/vet/test (Go) + smoke + smoke:web2 + format  |

## Planos de futuro

1. **Metadados em IPFS** com hash onchain (menor custo de armazenamento).
2. **Emissão em lote** para secretarias (`batchComplete`).
3. **Resgate de EDU** com parceiros (transporte, alimentação, material escolar) — já existe a
   liquidação on-chain via `grantEdu` no backend.
4. **Versionamento onchain** da matriz curricular e relatórios por rede pública.
5. **Notificações** (Telegram/e-mail)

## Licença

MIT
