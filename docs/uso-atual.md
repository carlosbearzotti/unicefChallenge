# EducaChain — Análise de Uso (o que o software faz)

> Visão 100% funcional: como o usuário entra, o que ele vê e o que ele pode fazer.
> Sem detalhes de tecnologia (contratos, linguagens, infra). Útil para reformular e melhorar o funcionamento.

---

## 1. Formas de acesso (entrada)

O app abre em um **portal de entrada** com dois caminhos:

1. **Entrar** — login por email e senha (conta Web2 criada anteriormente).
2. **Criar conta (Diretoria)** — só o _primeiro_ registro sem estar logado funciona (bootstrap);
   depois disso, apenas um usuário Diretoria autenticado consegue criar contas.
   Há uma tela de **Backend indisponível** quando a API não responde, com opção para tentar novamente.
   O simulador onchain é exclusivo do pitch e dos smoke tests, ativado explicitamente por
   `window.__APP_DEMO = true`.

**Consequência de uso:** quando não há backend, o uso real não prossegue. Quando a rede onchain está
indisponível, somente resgate, identidade e gestão emergencial do token são bloqueados.

Em uma instalação local nova, há três contas padrão: `diretor@educa.local` / `senha-diretor-1`,
`professor@educa.local` / `senha-professor-1` e `aluno@educa.local` / `senha-aluno-1`. O card de
bootstrap só aparece se não existir uma Diretoria ativa. O RPC é necessário para iniciar o backend;
uma queda posterior da rede EVM degrada somente as operações onchain.

---

## 2. Dois mundos no mesmo produto

| Mundo                       | O que é                                                                                                      | Requisito                           | Papéis                         |
| --------------------------- | ------------------------------------------------------------------------------------------------------------ | ----------------------------------- | ------------------------------ |
| **Demo onchain** (8 abas)   | Simula a blockchain: escolas, professores, alunos, módulos, certificados, EDU e auditoria                    | Nenhum (abre o arquivo)             | dono, escola, professor, aluno |
| **Plataforma Web2** (1 aba) | Jornada gamificada "de verdade": XP por conquistas, ranking, ciclos (Top 5 premiado), saldo e resgate de EDU | Backend em `localhost:3000` + login | Diretoria, Professor, Aluno    |

A Demo onchain usa **carteiras fixas** (Plataforma/dono, Escola, 2 Professores, 5 Alunos) — o usuário
troca de papel pelo seletor "Carteira" no topo. A plataforma Web2 usa **contas com email/senha** e
papel definido pelo perfil do usuário.

---

## 3. Papéis e permissões que o usuário percebe

### Demo onchain

| Papel                 | Consegue fazer                                                                                                                                   |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| **dono / Plataforma** | Cadastrar escolas                                                                                                                                |
| **escola**            | Registrar professores; criar módulos; ativar/desativar os próprios módulos; solicitar e finalizar revogação de certificados dos próprios módulos |
| **professor**         | Aparece nos módulos e nas métricas; pode registrar alunos (como responsável)                                                                     |
| **aluno**             | Matricular-se, concluir módulos, avaliar qualidade, transferir EDU, apelar revogação do próprio certificado                                      |
| **visitante**         | Só observa (registre-se como aluno para agir)                                                                                                    |

Obs. no demo: **qualquer** carteira conhecida pode registrar aluno sob um responsável conhecido
(escola, professor ou aluno), respeitando o teto anti-sybil.

### Plataforma Web2

| Papel         | Consegue fazer                                                                                                                                                                                                                                    |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Diretoria** | Criar usuários (qualquer papel); criar turmas; matricular alunos/professores em turmas; ver o ranking de XP e fechar ciclos (premia o Top 5 com créditos de EDU); registrar e remover identidade ERC-3643 de usuários; pausar/retomar o token EDU |
| **Professor** | Registrar conquistas para os alunos (título ≤ 100, XP > 0) — cada conquista soma XP e alimenta o ranking; ver o próprio histórico de conquistas                                                                                                   |
| **Aluno**     | Ver painel gamificado (XP, posição no ranking, conquistas, saldo pendente); vincular carteira; resgatar EDU (créditos de ciclo); ver saldo on-chain e histórico de prêmios de ciclo                                                               |

---

## 4. Demo onchain — o que cada aba faz

### 4.1 Demo onchain (Visão geral da rede)

Painel com números globais: módulos ativos, escolas, professores, alunos, conclusões, avaliações,
certificados e EDU em circulação. Dois blocos de qualidade:

- **Qualidade por professor**: média (0–5), nº de avaliações e nº de módulos de cada professor.
- **Módulos e aproveitamento**: por módulo, total de concluintes e nota média.

Uso: serve como "radiografia" da rede. Não tem ação, só leitura.

### 4.2 Gestão (Escola)

Aba de cadastros e manutenção:

- **Cadastrar escola** (papel dono): registra um endereço de escola. Lista as escolas ativas.
- **Registrar professor** (papel escola): vincula um professor. Lista professores + nº de módulos.
- **Registrar aluno**: pede endereço do aluno e do **responsável** (escola, professor ou aluno).
  Anti-sybil: um responsável registra até **3 alunos**. Lista alunos + responsável.
- **Criar módulo de aprendizado** (papel escola): título (máx. 100) + professor responsável.
- Lista de módulos com botão **ativar/desativar** — só a escola criadora do módulo pode alternar.

### 4.3 Minha Trilha

- **Trilhas disponíveis**: lista de módulos. Para o aluno: botão **Matricular** e depois
  **Concluir + ganhar EDU**. Módulos inativos aparecem bloqueados. Quem não é aluno vê o aviso
  "registre-se como aluno".
- **Meus certificados**: certificados do aluno da carteira selecionada, com status
  (ATIVO / EM APELO / REVOGADO / EXPIRADO), ID, data de emissão e professor.

### 4.4 Qualidade

- **Avaliar qualidade do ensino (1 a 5)**: o aluno escolhe um módulo **que concluiu e ainda não
  avaliou**, dá nota (1–5) e comenta (máx. 280). Avaliação é imutável e pública.
- **Avaliações registradas**: lista pública de avaliações (nota em estrelas, comentário, módulo, aluno, data).

### 4.5 Certificados

- **Verificar certificado**: informa endereço do aluno + ID do módulo e devolve o estado:
  ATIVO (válido), EM APELO, REVOGADO, EXPIRADO, ou "não encontrado".
- **Due process de revogação** (3 passos públicos):
  1. **Solicitar revogação** (escola do módulo) → certificado entra em **EM APELO**;
  2. **Apelar** (aluno ou responsável) → reativa o certificado, **desde que dentro da janela de 7 dias**;
  3. **Finalizar revogação** (escola) → só **após a janela de 7 dias**, marca **REVOGADO**.
- Certificados com mais de **365 dias** ficam **EXPIRADOS** automaticamente (nunca destruídos).
- **Certificados emitidos na rede**: lista pública de todos com status e ID.

### 4.6 Incentivos EDU

- **Saldo EDU** da carteira selecionada.
- **Transferir EDU**: envia EDU para outra carteira (valida saldo e endereço).
- **Como funciona o incentivo** (regras visíveis): recompensa por conclusão (+10 EDU), bônus de
  qualidade (+2 EDU quando o módulo tem nota média ≥ 4 e ≥ 2 avaliações nos últimos 30 dias), janela
  de avaliação (30 dias após concluir), validade do certificado (365 dias), teto anti-sybil (3 alunos/responsável).
- **Transferências recentes**: histórico de transferências (origem → destino, valor).

### 4.7 Auditoria

Registro público imutável de ações sensíveis: escola cadastrada/removida, professor
cadastrado/desativado, aluno registrado, módulo criado/ativado/desativado, revogação em apelo,
apelo registrado, certificado revogado, recompensa/bônus atualizado, EDU concedido. Cada linha mostra
ação, ator, detalhe e data.

### 4.8 Ledger Público

Feed cronológico de todos os eventos da rede (matrícula, conclusão, avaliação, transferência,
revogação etc.) com dados brutos. Serve para rastreabilidade completa.

---

## 5. Plataforma Web2 — fluxos por papel

### 5.1 Login e sessão

- Login com email/senha guarda token e perfil; mantém a sessão ao reabrir.
- Botão **Sair** encerra a sessão e volta ao portal.
- Após login, o app abre automaticamente na aba **Plataforma** e mostra o painel do papel.

### 5.2 Diretoria

- **Criar usuário**: nome, email, senha (mín. 8) e papel (Diretor/Professor/Aluno).
- **Criar turma**: título e descrição.
- **Matricular usuário**: escolhe turma, informa o `user_id` (UUID) e o papel (Aluno/Professor).
- **Ranking de XP**: lista dos alunos ordenados por XP com posição — alimentado pelas conquistas
  do professor.
- **Fechar ciclo (Top 5)**: encerra a temporada, premia os 5 primeiros do ranking com créditos de
  EDU (`tokens_rewarded_balance`) e, por padrão, zera o XP iniciando nova temporada. (Também pode
  haver fechamento automático por cron via `CYCLE_INTERVAL`.)
- **Identidade ERC-3643 (onboarding)**: dado o `user_id`, registra a identidade on-chain do aluno
  (necessária para ele poder **resgatar EDU**). Lista alunos com identidade e permite **remover**.
- **Gestão do token EDU**: botões **Pausar token** / **Retomar token** (emergência — enquanto pausado,
  nenhuma transferência de EDU acontece).

### 5.3 Professor

- **Registrar conquista**: escolhe o aluno (e opcionalmente a turma), dá um título (máx. 100) e o
  XP (maior que zero). A conquista soma XP ao aluno na hora e alimenta o ranking.
- **Histórico de conquistas**: lista das conquistas que o professor já registrou, com aluno, XP,
  turma e data.

### 5.4 Aluno

- **Painel gamificado**: XP atual, posição no ranking da temporada, número de participantes e as
  conquistas recebidas (com XP, turma e data).
- **Saldo pendente de EDU**: total de créditos de ciclo ainda não resgatados.
- **Resgatar EDU**: valida a identidade on-chain e liquida o saldo pendente via `grantEdu` da
  Diretoria. Mensagens de erro distinguem "identidade não registrada" de "identidade sem claim válido".
- **Vincular carteira (para resgate)**: informa o endereço da carteira, clica em **Obter desafio**
  (recebe um nonce), assina fora do app (EIP-191) e cola a assinatura para concluir a vinculação.
- **Saldo on-chain de EDU**: saldo real da carteira vinculada (já liquidado).
- **Histórico de prêmios de ciclo**: para cada ciclo fechado em que o aluno entrou no Top 5, o valor
  de EDU (pendente/resgatado) e o `tx_hash` do resgate quando concluído.

---

## 6. Ciclo de vida do incentivo EDU (do off-chain ao on-chain)

1. Diretoria cria turma e matricula aluno/professor.
2. Professor registra **conquistas** que somam **XP** ao aluno (alimentando o ranking).
3. No **fechamento do ciclo**, o **Top 5** do ranking recebe crédito de EDU **pendente**
   (`tokens_rewarded_balance`); por padrão o XP zera e uma nova temporada começa.
4. Aluno vincula carteira (desafio + assinatura).
5. Diretoria registra a **identidade ERC-3643** do aluno.
6. Aluno clica **Resgatar EDU** → sistema valida identidade on-chain e a Diretoria assina o
   `grantEdu` (relayer paga o gás). Os prêmios do ciclo ficam marcados como **resgatados**
   (`cycle_awards.is_withdrawn`) e o saldo pendente zera.
7. Saldo aparece no **saldo on-chain** da carteira.

> Observação de uso: no demo onchain o EDU é ganho direto ao **concluir módulo**; na plataforma Web2
> o EDU é conquistado pelo **Top 5 do ranking de XP** a cada ciclo. São duas mecânicas de incentivo
> coexistindo.

---

## 7. Regras que o usuário sente na prática

- Participar exige **registrar-se como aluno** sob um responsável (máx. 3 por responsável).
- Avaliar só módulos **concluídos** e **dentro da janela** (30 dias); uma avaliação por módulo.
- Bônus de qualidade depende de o módulo ter nota média ≥ 4 e ≥ 2 avaliações recentes.
- Certificado: ATIVO → EM APELO (revogação solicitada) → REVOGADO/ATIVO; EXPIRADO após 365 dias.
- Revogação só é finalizada após a janela de apelo (7 dias); apelar reativa.
- Limites de texto: título de módulo/conquista ≤ 100, comentário de avaliação ≤ 280.
- Na plataforma Web2, **só o Top 5 do ranking** recebe crédito de EDU no fechamento de cada ciclo.
- EDU só circula entre carteiras com identidade verificada (token é compliado).

---

## 8. Pontos de atenção para reformulação (fricções observadas)

1. **Duas mecânicas de incentivo paralelas** (concluir módulo na demo vs. Top 5 do ranking na Web2)
   podem confundir — vale unificar a linguagem de "módulos/conquistas/XP".
2. **Entrada em dois passos**: mesmo quem quer só testar a demo passa por um portal de login com
   backend. O atalho "Continuar no modo demo" existe, mas a primeira tela já informa "verificando
   backend…".
3. **Identidade é passo manual da Diretoria**: sem o onboarding ERC-3643, o aluno não consegue
   resgatar. O erro avisa, mas o fluxo ideal poderia sugerir o próximo passo na tela do aluno.
4. **Vincular carteira é manual** (obter desafio, assinar fora do app, colar assinatura). Frágil para
   o público-alvo (escola/educação); uma carteira embarcada ou QR tornaria o uso mais simples.
5. **Registro de aluno exige endereço do responsável** na demo — o conceito é bem explicado, mas o
   preenchimento de endereços hex é pouco amigável fora de contexto técnico.
6. **A escola vê o ranking, mas não o desempenho por turma**: o painel da Diretoria (Web2) mostra o
   ranking de XP global, não a evolução por turma/professor. A "visão geral" detalhada só existe na
   demo onchain.
7. **Sem fluxo de matrícula do aluno por conta própria na Web2**: quem matricula é a Diretoria.
   Pode ser intencional, mas limita a autonomia do aluno.
8. **Feedback ao professor**: na demo, a qualidade é agregada por professor, mas não há tela em que o
   professor veja suas avaliações detalhadas.
9. **Reiniciar demo** destrói todo o estado (localStorage) — útil em apresentação, mas fácil de perder
   dados de teste por engano.
10. **Abas "Auditoria" e "Ledger"** exibem dados brutos/técnicos (IDs hex, JSON) — excelentes para
    credibilidade, porém de leitura difícil para público não técnico em uma demo.
