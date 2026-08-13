# Especificação — Sistema Educacional Híbrido (Web2 + Web3)

> Documento de design atualizado (spec). A implementação real está no repositório e é **mais
> completa** que esta especificação em pontos-chave (ver [Gap analysis](#gap-analysis-spec-x-implementacao)).
> Este arquivo preserva a spec como referência para o pitch e a apresentação.

## Contexto

Sistema Educacional Híbrido (Web2 + Web3) com emissão de tokens de recompensa baseados em
identidade (Padrão ERC-3643 / T-REX).

### 1. Visão Geral da Arquitetura e Matriz de Acesso (RBAC)

O sistema opera sob um modelo híbrido para maximizar a segurança e eliminar os custos de rede
(gas fees) para os alunos:

- **Camada Off-chain (Web2):** gerencia a autenticação e a **jornada gamificada** (turmas,
  conquistas de XP, ranking e ciclos que premiam o Top 5) no banco relacional.
- **Camada On-chain (Web3):** controla a liquidação financeira e a conformidade
  regulatória/identitária via Smart Contracts (ERC-3643).

#### Matriz de Permissões

| Papel           | Escopo Off-Chain (Banco de Dados)                                                              | Escopo On-Chain (Smart Contracts)                                                                                |
| --------------- | ---------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| Diretor (Admin) | Gestão total de usuários, criação de turmas, fechamento de ciclo (premia o Top 5) e moderação. | Gerenciamento do IdentityRegistry (adicionar/remover identidades), emissão de tokens (Mint) e controle de pausa. |
| Professor       | Registro de conquistas que somam XP ao aluno (alimenta o ranking de ciclos).                   | Nenhuma ação direta. As conquistas geram XP off-chain; o Top 5 do ciclo recebe "saldo pendente" de EDU.          |
| Aluno           | Painel gamificado (XP, posição, conquistas), saldo pendente e histórico de prêmios de ciclo.   | Consulta de saldo on-chain e solicitação de resgate (withdraw) para a carteira pessoal via Relayer.              |

### 2. Modelagem do Banco de Dados Relacional (PostgreSQL)

Este esquema garante a persistência das interações acadêmicas e atua como ponte segura entre o
login tradicional e o ambiente descentralizado.

```sql
-- 1. Definição de Papéis
CREATE TYPE user_role AS ENUM ('DIRECTOR', 'TEACHER', 'STUDENT');

-- 2. Tabela de Usuários (Central de Autenticação e Vínculo Web3)
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role user_role NOT NULL,
    wallet_address VARCHAR(42) UNIQUE, -- Endereço da carteira EVM (0x...)
    identity_contract VARCHAR(42),     -- Endereço do ONCHAINID associado
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 3. Tabela de Disciplinas/Turmas
CREATE TABLE courses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title VARCHAR(255) NOT NULL,
    description TEXT,
    director_id UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 4. Matrículas (Vínculo de Usuários com Disciplinas)
CREATE TABLE course_enrollments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id UUID REFERENCES courses(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    role user_role NOT NULL DEFAULT 'STUDENT',    -- aluno ou professor na turma
    enrolled_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(course_id, user_id)
);

-- 5. Métricas de gamificação por aluno (XP do ciclo + saldos de EDU)
CREATE TABLE school_metrics (
    user_id                 UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    current_xp_points       BIGINT NOT NULL DEFAULT 0,
    tokens_rewarded_balance DECIMAL(18, 8) NOT NULL DEFAULT 0,  -- crédito de ciclo pendente de resgate
    total_tokens_withdrawn  DECIMAL(18, 8) NOT NULL DEFAULT 0,
    season                  INT NOT NULL DEFAULT 1,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 6. Conquistas registradas pelo professor (fonte única de XP)
CREATE TABLE achievements_log (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    teacher_id    UUID NOT NULL REFERENCES users(id),
    student_id    UUID NOT NULL REFERENCES users(id),
    course_id     UUID REFERENCES courses(id) ON DELETE SET NULL,
    title         VARCHAR(255) NOT NULL,   -- máx. 100 validado na API
    xp_awarded    BIGINT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 7. Histórico de fechamentos de ciclo (regra do Top 5)
CREATE TABLE cycle_history (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    closed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    season     INT NOT NULL,
    reset_xp   BOOLEAN NOT NULL DEFAULT TRUE,
    closed_by  UUID REFERENCES users(id),
    note       TEXT
);

-- 8. Prêmios distribuídos em cada ciclo (vinculados ao resgate on-chain)
CREATE TABLE cycle_awards (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cycle_id      UUID NOT NULL REFERENCES cycle_history(id) ON DELETE CASCADE,
    student_id    UUID NOT NULL REFERENCES users(id),
    amount        DECIMAL(18, 8) NOT NULL,
    is_withdrawn  BOOLEAN NOT NULL DEFAULT FALSE,
    withdrawn_tx  VARCHAR(66),               -- tx_hash do grantEdu on-chain
    withdrawn_at  TIMESTAMPTZ
);
```

> **Nota:** `users.is_verified_onchain` (BOOLEAN) registra se a Diretoria já aprovou a identidade
> ERC-3643 do usuário. As tabelas `assignments`/`submissions` da primeira versão foram **removidas**
> do modelo: a recompensa deixou de ser `nota/10 × max_tokens` por atividade e passou a ser
> concedida ao **Top 5 do ranking de XP** no fechamento de cada ciclo.

### 3. Implementação dos Smart Contracts (Solidity)

A implementação segue uma versão otimizada do ERC-3643, exigindo que qualquer movimentação de
fundos passe pela checagem de identidade.

#### A. Contrato: `IdentityRegistry.sol` (versão conceitual)

```solidity
// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

/**
 * @title IdentityRegistry
 * @dev Mapeia e autoriza endereços de carteiras aos seus respectivos contratos de identidade.
 * Apenas o Diretor possui permissão de escrita.
 */
contract IdentityRegistry {
    address public director;

    // Mapeamentos de conformidade
    mapping(address => address) private _identities;
    mapping(address => bool) private _verifiedAddresses;

    event IdentityRegistered(address indexed userAddress, address indexed identityContract);
    event IdentityRemoved(address indexed userAddress);

    modifier onlyDirector() {
        require(msg.sender == director, "IdentityRegistry: Acesso restrito a Diretoria");
        _;
    }

    constructor() {
        director = msg.sender;
    }

    /**
     * @dev Registra a identidade do aluno, habilitando-o a receber tokens.
     */
    function registerIdentity(address _userAddress, address _identityContract) external onlyDirector {
        require(_userAddress != address(0), "IdentityRegistry: Endereco invalido");
        require(_identityContract != address(0), "IdentityRegistry: Contrato invalido");

        _identities[_userAddress] = _identityContract;
        _verifiedAddresses[_userAddress] = true;

        emit IdentityRegistered(_userAddress, _identityContract);
    }

    /**
     * @dev Revoga o acesso do aluno ao ecossistema de tokens.
     */
    function removeIdentity(address _userAddress) external onlyDirector {
        require(_verifiedAddresses[_userAddress], "IdentityRegistry: Identidade nao encontrada");

        _identities[_userAddress] = address(0);
        _verifiedAddresses[_userAddress] = false;

        emit IdentityRemoved(_userAddress);
    }

    function isVerified(address _userAddress) external view returns (bool) {
        return _verifiedAddresses[_userAddress];
    }

    function identity(address _userAddress) external view returns (address) {
        return _identities[_userAddress];
    }
}
```

> **Nota de implementação:** a implementação real em `contracts/identity/` usa a **stack ERC-3643/
> T-REX completa**: `ONCHAINID` (ERC-734/735), `ClaimTopicsRegistry` e `TrustedIssuersRegistry`
> além do `IdentityRegistry`. `isVerified` não é apenas uma flag: exige que a carteira possua um
> **claim emitido por emissor confiável (a Diretoria)** para um tópico registrado
> (`_hasValidClaim`), com `TokenSender` presente porém desativado por padrão.

#### B. Contrato: `EduToken.sol` (real: `EduToken`/`EDU`)

```solidity
// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import "@openzeppelin/contracts/token/ERC20/ERC20.sol";
import "@openzeppelin/contracts/token/ERC20/extensions/ERC20Permit.sol";
import "@openzeppelin/contracts/access/Ownable.sol";
import "@openzeppelin/contracts/utils/Pausable.sol";
import "./identity/IdentityRegistry.sol";
import "./identity/TREXErrors.sol";

/**
 * @title EduToken
 * @dev Token de incentivo EDU (ERC-20) com conformidade ERC-3643/T-REX. Possui teto de
 * emissão, cunhagem restrita ao EducaChain (minter) e validação de identidade: todo
 * destinatário de EDU (mint ou transferência) precisa ter identidade verificada na
 * IdentityRegistry (claims emitidos pela Diretoria).
 * Também implementa ERC-20 Permit (EIP-2612) para autorizações gasless.
 */
contract EduToken is ERC20, ERC20Permit, Ownable, Pausable {
    uint256 public constant MAX_SUPPLY = 100_000_000 * 10 ** 18;
    address public minter;
    IdentityRegistry public identityRegistry;
    address public tokenSender; // desativado por padrão (address(0))

    modifier onlyMinter() {
        require(msg.sender == minter, "EduToken: nao autorizado");
        _;
    }

    /// @notice Consulta de conformidade ERC-3643: devolve (podeReceber, errorCode bytes1).
    function canTransfer(address to) public view returns (bool, bytes1) {
        if (to == address(0)) return (false, TREXErrors.CL_IDENTITY_NOT_REGISTERED);
        if (address(identityRegistry) == address(0)) return (true, TREXErrors.CL_VERIFIED_AND_TRANSFERABLE);
        if (!identityRegistry.contains(to)) return (false, TREXErrors.CL_IDENTITY_NOT_REGISTERED);
        if (!identityRegistry.isVerified(to)) return (false, TREXErrors.CL_NON_VERIFIED);
        return (true, TREXErrors.CL_VERIFIED_AND_TRANSFERABLE);
    }

    /// @notice Cunha EDU para um destinatário (somente o minter = EducaChain), com compliance.
    function mint(address to, uint256 amount) external onlyMinter {
        require(totalSupply() + amount <= MAX_SUPPLY, "EduToken: limite de emissao");
        _mint(to, amount);
    }

    /// @notice Compliance aplicado em toda operação de saldo (mint/transfer/burn).
    function _update(address from, address to, uint256 value) internal virtual override {
        _requireNotPaused();
        if (to != address(0)) {
            (bool can, bytes1 code) = canTransfer(to);
            require(can, TREXErrors.message(code));
        }
        if (from != address(0) && from != address(tokenSender)) {
            (bool can, bytes1 code) = canTransfer(from);
            require(can, TREXErrors.message(code));
        }
        super._update(from, to, value);
    }
}
```

> **Nota de implementação:** o nome/símbolo reais são **`EduToken`/`EDU`** (não "EduReward/EDUR").
> A cunhagem não é restrita ao endereço da Diretoria diretamente: o **minter é o contrato
> `EducaChain`**, e a Diretoria liquida via `grantEdu(aluno, valor)` (assinado pela chave da
> Diretoria no backend/relayer). `canTransfer` retorna `(bool, bytes1)` com o error code T-REX
> exato (`CL_IDENTITY_NOT_REGISTERED` vs `CL_NON_VERIFIED`) para o backend diferenciar e retornar
> a mensagem correta ao aluno.

### 4. Integração do Sistema (O Ciclo de Vida do Token)

A arquitetura foi desenhada para que a lógica de negócios diária ocorra off-chain, reservando o
ambiente on-chain estritamente para a liquidação de ativos.

- **Onboarding (Cadastro de Identidade):** o Diretor aprova a entrada de um novo aluno, registrando
  seus dados na tabela `users` e vinculando a carteira (`link-wallet`). O backend institucional
  assina e executa o onboarding ERC-3643 completo: **deploy do ONCHAINID** (ERC-734/735), emissão
  dos **claims da Diretoria** (`ALUNO_ATIVO`, `APROVADO_KYC` via `addClaim`) e registro da carteira
  no `IdentityRegistry` (`registerIdentity`) — habilitando o aluno a receber EDU.
- **Gamificação (Jornada Off-chain):** o Professor registra **conquistas** que somam **XP** ao aluno
  em `school_metrics.current_xp_points`. Um **ranking** ordena os alunos por XP. No **fechamento do
  ciclo** (manual via `POST /api/cycle/close` ou cron `CYCLE_INTERVAL`), o **Top N** (padrão 5)
  recebe crédito em `school_metrics.tokens_rewarded_balance` e cada prêmio é gravado em
  `cycle_awards`; por padrão (`CYCLE_RESET_XP=true`) o XP zera e uma nova temporada começa.
- **Resgate (Withdrawal):** o aluno, ao acessar seu dashboard, solicita o resgate do seu saldo
  pendente. O sistema valida `tokens_rewarded_balance > 0` e confere a identidade on-chain via
  `EduToken.canTransfer()` (eth_call), diferenciando "identidade não registrada" de "sem claim válido".
- **Liquidação via Relayer:** o servidor Web2 atua como um Relayer, invocando **`grantEdu(aluno,
valor)`** no `EducaChain` (o minter real do `EduToken`) assinado pela chave da Diretoria. A
  instituição cobre a taxa de gás da transação. Se a transação on-chain for bem-sucedida, o saldo
  `tokens_rewarded_balance` zera e os prêmios do ciclo (`cycle_awards`) são marcados
  `is_withdrawn = TRUE` com o `tx_hash` em `withdrawn_tx`.

---

## Gap analysis: spec × implementação

| Item da spec                                                              | Implementação real (no repositório)                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `IdentityRegistry` simplificado (só `director` + `_verifiedAddresses`)    | Stack **ERC-3643/T-REX completa** em `contracts/identity/`: `ONCHAINID` (ERC-734/735), `ClaimTopicsRegistry`, `TrustedIssuersRegistry`, `IdentityRegistry`, `TokenSender` (desativado por padrão), `TREXErrors`. `isVerified` exige claim válido de emissor confiável (não apenas flag).                                                                                                                                                                                                                   |
| `EduTokenERC3643` com `mint` restrito ao `director`, `canTransfer → bool` | `EduToken` (ERC-20 capped + Permit + Pausable + Ownable) com `minter` = `EducaChain`; `canTransfer → (bool, bytes1)` e mensagem T-REX exata (`TREXErrors.message`); compliance no `_update` para mint/transfer.                                                                                                                                                                                                                                                                                            |
| Resgate: backend chama `mint()` no token                                  | Backend valida identidade via `EduToken.canTransfer()` (eth_call) e submete **`grantEdu(aluno, valor)`** no `EducaChain` (que é o minter) assinado pela Diretoria; relayer paga o gás; prêmios do ciclo (`cycle_awards`) marcados `is_withdrawn = TRUE` com `tx_hash` em `withdrawn_tx` e `tokens_rewarded_balance` zerado.                                                                                                                                                                                |
| Schema SQL acima                                                          | Implementação em `backend/internal/store/migrations/006_gamification.sql` (`school_metrics`, `achievements_log`, `cycle_history`, `cycle_awards`, `users.is_verified_onchain`). O schema descreve a **versão gamificada** (a spec antiga de `assignments`/`submissions` foi substituída). Migrations `002_hybrid.sql` a `005_student_comment.sql` permanecem aplicadas no banco por compatibilidade de `_migrations`, mas as tabelas `assignments`/`submissions` ficaram **obsoletas e sem código ativo**. |
| Nome/símbolo "EduReward/EDUR"                                             | Real: **"EduToken/EDU"**.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| Account abstraction (ERC-4337) citado em documentos antigos               | Não necessário: o relayer com a chave da Diretoria liquida `grantEdu` sem meta-tx nem custo para o aluno.                                                                                                                                                                                                                                                                                                                                                                                                  |
| Diretoria emite claims de identidade                                      | Implementado: `POST /api/identity/register` faz deploy do ONCHAINID + `addClaim` (ALUNO_ATIVO, APROVADO_KYC) + `registerIdentity`, com endereço da Diretoria derivado da chave privada quando `DIRECTOR_ADDRESS` não está setada.                                                                                                                                                                                                                                                                          |
