// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import "@openzeppelin/contracts/token/ERC1155/ERC1155.sol";
import "@openzeppelin/contracts/access/Ownable.sol";
import "./EduToken.sol";
import "./identity/IdentityRegistry.sol";

/**
 * @title EducaChain
 * @dev Infraestrutura onchain para controle de qualidade do ensino e
 * incentivos à melhoria da formação dos alunos.
 *
 * Quatro pilares:
 *  1. CERTIFICAÇÃO ONCHAIN  -> NFT (ERC-1155) emitido a cada módulo concluído
 *  2. QUALIDADE DO ENSINO   -> avaliações imutáveis e públicas por professor
 *  3. INCENTIVOS (EDU)      -> token ERC-20 real, com teto de emissão
 *  4. AUDITORIA & DUE PROCESS -> log onchain de ações sensíveis + ciclo de
 *     revogação com janela de apelo (o certificado nunca some; muda de status).
 *
 * Todos os registros são públicos e verificáveis (transparência/rastreabilidade).
 */
contract EducaChain is ERC1155, Ownable {
    /// ---------- Constantes ----------
    uint256 public constant MAX_RATING = 5;
    uint256 public constant EDU_DECIMALS = 18;
    uint256 public constant QUALITY_BONUS_THRESHOLD = 4; // nota média mínima
    uint256 public constant QUALITY_BONUS_MIN_ASSESSMENTS = 2; // nº mínimo de avaliações recentes
    uint256 public constant QUALITY_BONUS_WINDOW = 30 days; // janela de avaliações consideradas
    uint256 public constant ASSESSMENT_WINDOW = 30 days; // prazo p/ avaliar após concluir
    uint256 public constant REVOCATION_APPEAL_WINDOW = 7 days; // prazo de apelo na revogação
    uint256 public constant CERTIFICATE_VALIDITY = 365 days; // validade do certificado
    uint256 public constant MAX_TITLE_LENGTH = 100;
    uint256 public constant MAX_COMMENT_LENGTH = 280;
    uint256 public constant MAX_STUDENTS_PER_GUARDIAN = 3; // anti-sybil

    /// ---------- Tipos ----------
    struct Teacher {
        bool isActive;
        uint256 moduleCount;
        uint256 studentCompletions;
        uint256 assessmentCount;
        uint256 assessmentSum;
    }

    struct Module {
        uint256 id;
        string title;
        address teacher;
        address creator; // escola que criou o módulo
        uint256 createdAt;
        bool active;
        uint256 completions;
        uint256 assessmentCount;
        uint256 assessmentSum;
    }

    struct Assessment {
        address student;
        uint256 moduleId;
        uint8 rating; // 1 a 5
        string comment;
        uint256 timestamp;
    }

    struct Student {
        bool active;
        address guardian; // responsável (anti-sybil)
        uint256 registeredAt;
        uint256 completionCount;
    }

    struct AuditEntry {
        address actor;
        string action;
        string detail;
        uint256 timestamp;
    }

    /// ---------- Estado ----------
    EduToken public eduToken;

    /// @notice Registro de identidade ERC-3643: destinatário de EDU precisa ser verificado.
    IdentityRegistry public identityRegistry;

    uint256 public rewardPerCompletion = 10 * 10 ** EDU_DECIMALS;
    uint256 public bonusPerCompletion = 2 * 10 ** EDU_DECIMALS;

    uint256 public moduleCounter;
    mapping(uint256 => Module) public modules;

    uint256 public assessmentCounter;
    mapping(uint256 => Assessment) public assessments;

    uint256 public auditCount;
    mapping(uint256 => AuditEntry) public audit;

    mapping(address => bool) public schools;
    mapping(address => bool) public isTeacher;
    mapping(address => Teacher) public teachers;

    // Alunos (identidade + anti-sybil): para participar é preciso estar registrado.
    mapping(address => Student) public students;
    mapping(address => uint256) public guardianStudentCount;

    // Matrículas: student => lista de módulos
    mapping(address => uint256[]) internal _enrolled;
    // Conclusões: (student, moduleId) => concluído
    mapping(address => mapping(uint256 => bool)) public hasCompleted;
    // Momento da conclusão (base para janela de avaliação e validade)
    mapping(address => mapping(uint256 => uint256)) public completedAt;
    // Avaliação única: (student, moduleId) => já avaliou
    mapping(address => mapping(uint256 => bool)) public hasAssessed;
    // Avaliações por módulo (para calcular bônus por janela de tempo)
    mapping(uint256 => uint256[]) private _moduleAssessmentTimestamps;
    mapping(uint256 => uint8[]) private _moduleAssessmentRatings;

    // Certificado: certificateId => metadata JSON armazenada onchain
    mapping(uint256 => string) public certificateMeta;
    // Ciclo de revogação (due process): certificateId => estado
    mapping(uint256 => CertificateState) public certificateStates;

    struct CertificateState {
        uint256 revokeRequestedAt; // 0 = sem pedido de revogação
        bool revoked; // revogado definitivamente
    }

    /// ---------- Eventos (transparência) ----------
    event SchoolAdded(address indexed school);
    event SchoolRemoved(address indexed school);
    event TeacherRegistered(address indexed teacher);
    event ModuleCreated(uint256 indexed moduleId, string title, address indexed teacher);
    event ModuleStatusChanged(uint256 indexed moduleId, bool active);
    event StudentRegistered(address indexed student, address indexed guardian);
    event Enrolled(address indexed student, uint256 indexed moduleId);
    event ModuleCompleted(address indexed student, uint256 indexed moduleId, uint256 certificateId, uint256 reward);
    event QualityBonusPaid(address indexed student, uint256 indexed moduleId, uint256 bonus);
    event QualityAssessed(uint256 indexed moduleId, address indexed student, uint8 rating, string comment);
    event CertificateRevocationRequested(uint256 indexed certificateId, address indexed student, uint256 moduleId);
    event CertificateAppealed(uint256 indexed certificateId, address indexed student, uint256 moduleId);
    event CertificateRevoked(uint256 indexed certificateId, address indexed student, uint256 moduleId);
    event RewardUpdated(uint256 newReward);
    event BonusUpdated(uint256 newBonus);
    event AuditRecorded(address indexed actor, string action, string detail, uint256 timestamp);
    event IdentityRegistryUpdated(address indexed identityRegistry);

    /// ---------- Modificadores ----------
    modifier onlySchool() {
        require(schools[_msgSender()], "EducaChain: somente escolas");
        _;
    }

    /// ---------- Meta-transações (EIP-712 / gasless) ----------
    /// @dev O aluno/escola assinam a intenção off-chain; o relayer (Diretoria) valida
    /// a assinatura e submete a transação on-chain pagando o gás. O contrato executa
    /// a função como se fosse o signatário (`_msgSender()`).
    struct MetaTransaction {
        address from; // signatário autorizado
        uint256 nonce; // anti-replay
        uint256 expiry; // deadline Unix
        bytes functionSignature; // calldata da função alvo (ex.: enroll(1))
    }

    bytes32 public constant META_TX_TYPEHASH =
        keccak256("MetaTransaction(address from,uint256 nonce,uint256 expiry,bytes functionSignature)");
    bytes32 public constant EIP712_DOMAIN_TYPEHASH =
        keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)");
    bytes32 public constant META_TX_NAME_HASH = keccak256("EducaChain");
    bytes32 public constant META_TX_VERSION_HASH = keccak256("1");

    /// @notice Nonce por carteira (anti-replay de meta-transações).
    mapping(address => uint256) public nonces;

    /// @notice Signatário temporário durante a execução de uma meta-transação.
    address private _metaSender;

    function _msgSender() internal view override returns (address) {
        return _metaSender == address(0) ? super._msgSender() : _metaSender;
    }

    function domainSeparatorV4() public view returns (bytes32) {
        return keccak256(
            abi.encode(
                EIP712_DOMAIN_TYPEHASH,
                META_TX_NAME_HASH,
                META_TX_VERSION_HASH,
                block.chainid,
                address(this)
            )
        );
    }

    /// @notice Executa uma meta-transação validada por assinatura EIP-712.
    /// @dev Apenas o relayer (msg.sender) paga o gás; o signatário é o `metaTx.from`.
    function executeMetaTransaction(
        MetaTransaction calldata metaTx,
        uint8 v,
        bytes32 r,
        bytes32 s
    ) external returns (bytes memory) {
        require(block.timestamp <= metaTx.expiry, "meta-tx expirada");
        require(metaTx.nonce == nonces[metaTx.from], "nonce invalido");
        bytes32 digest = keccak256(
            abi.encodePacked(
                "\x19\x01",
                domainSeparatorV4(),
                keccak256(
                    abi.encode(
                        META_TX_TYPEHASH,
                        metaTx.from,
                        metaTx.nonce,
                        metaTx.expiry,
                        keccak256(metaTx.functionSignature)
                    )
                )
            )
        );
        address recovered = ecrecover(digest, v, r, s);
        require(recovered != address(0) && recovered == metaTx.from, "assinatura invalida");

        nonces[metaTx.from]++;
        _metaSender = metaTx.from;
        (bool success, bytes memory result) = address(this).delegatecall(metaTx.functionSignature);
        _metaSender = address(0);
        require(success, _getRevertMsg(result));
        return result;
    }

    function _getRevertMsg(bytes memory data) internal pure returns (string memory) {
        if (data.length < 68) return "meta-tx falhou";
        bytes4 sig;
        assembly {
            sig := mload(add(data, 32))
        }
        if (sig != 0x08c379a0) return "meta-tx falhou"; // Error(string)
        uint256 len;
        assembly {
            len := mload(add(data, 68))
        }
        if (len > data.length - 68) return "meta-tx falhou";
        bytes memory msgBytes = new bytes(len);
        for (uint256 i = 0; i < len; i++) {
            msgBytes[i] = data[i + 68];
        }
        return string(msgBytes);
    }

    constructor(address token_) ERC1155("https://educachain.example/metadata/{id}.json") Ownable(msg.sender) {
        require(token_ != address(0), "endereco invalido");
        eduToken = EduToken(token_);
    }

    /// @notice Vincula o registro de identidade ERC-3643 usado na compliance do token.
    function setIdentityRegistry(address registry) external onlyOwner {
        require(registry != address(0), "endereco invalido");
        identityRegistry = IdentityRegistry(registry);
        emit IdentityRegistryUpdated(registry);
    }

    /// @notice Verifica que a carteira tem identidade ERC-3643 registrada e verificada.
    function _requireVerifiedIdentity(address account) internal view {
        require(address(identityRegistry) != address(0), "identidade nao configurada");
        require(identityRegistry.isVerified(account), "identidade nao verificada");
    }

    /// @notice Concede EDU a um aluno (faucet do dono para a demo).
    function grantEdu(address student, uint256 amount) external onlyOwner {
        require(student != address(0), "endereco invalido");
        _requireVerifiedIdentity(student);
        eduToken.mint(student, amount);
        _audit("EDU_CONCEDIDO", string(abi.encodePacked(_addressToString(student), ":", _uintToString(amount))));
    }

    /// ---------- Gestão escolar ----------
    function addSchool(address school) external onlyOwner {
        require(school != address(0), "endereco invalido");
        schools[school] = true;
        _audit("ESCOLA_CADASTRADA", _addressToString(school));
        emit SchoolAdded(school);
    }

    function removeSchool(address school) external onlyOwner {
        require(schools[school], "escola nao cadastrada");
        schools[school] = false;
        _audit("ESCOLA_REMOVIDA", _addressToString(school));
        emit SchoolRemoved(school);
    }

    /// ---------- Professores ----------
    function registerTeacher(address teacher) external onlySchool {
        require(teacher != address(0), "endereco invalido");
        require(!isTeacher[teacher], "professor ja cadastrado");
        isTeacher[teacher] = true;
        teachers[teacher].isActive = true;
        _audit("PROFESSOR_CADASTRADO", _addressToString(teacher));
        emit TeacherRegistered(teacher);
    }

    /// @notice Desativa professor e também os módulos que ele ministra.
    function deactivateTeacher(address teacher) external onlySchool {
        require(isTeacher[teacher], "nao e professor");
        teachers[teacher].isActive = false;
        for (uint256 i = 1; i <= moduleCounter; i++) {
            if (modules[i].teacher == teacher) modules[i].active = false;
        }
        _audit("PROFESSOR_DESATIVADO", _addressToString(teacher));
    }

    /// ---------- Módulos (trilhas de aprendizado) ----------
    function createModule(string memory title, address teacher) external onlySchool {
        require(isTeacher[teacher], "professor nao cadastrado");
        require(bytes(title).length > 0, "titulo obrigatorio");
        require(bytes(title).length <= MAX_TITLE_LENGTH, "titulo muito longo");
        moduleCounter++;
        Module storage m = modules[moduleCounter];
        m.id = moduleCounter;
        m.title = title;
        m.teacher = teacher;
        m.creator = _msgSender();
        m.createdAt = block.timestamp;
        m.active = true;
        teachers[teacher].moduleCount++;
        _audit("MODULO_CRIADO", string(abi.encodePacked(_uintToString(moduleCounter), ":", title)));
        emit ModuleCreated(moduleCounter, title, teacher);
    }

    function setModuleActive(uint256 moduleId, bool active) external onlySchool {
        Module storage m = modules[moduleId];
        require(m.id != 0, "modulo nao existe");
        require(m.creator == _msgSender(), "somente a escola do modulo");
        m.active = active;
        _audit(active ? "MODULO_ATIVADO" : "MODULO_DESATIVADO", _uintToString(moduleId));
        emit ModuleStatusChanged(moduleId, active);
    }

    /// ---------- Alunos (identidade + anti-sybil) ----------
    /// @notice Registra um aluno sob a responsabilidade de um ator conhecido.
    /// @dev Anti-sybil: um responsável pode registrar no máximo
    /// MAX_STUDENTS_PER_GUARDIAN alunos. Somente alunos registrados participam.
    function registerStudent(address student, address guardian) external {
        require(student != address(0), "endereco invalido");
        require(guardian != address(0), "responsavel invalido");
        require(student != guardian, "responsavel deve ser outro endereco");
        require(students[student].registeredAt == 0, "aluno ja registrado");
        require(_isKnownActor(guardian), "responsavel deve ser ator conhecido");
        require(
            guardianStudentCount[guardian] < MAX_STUDENTS_PER_GUARDIAN,
            "limite de alunos por responsavel"
        );
        students[student] = Student(true, guardian, block.timestamp, 0);
        guardianStudentCount[guardian]++;
        _audit("ALUNO_CADASTRADO", string(abi.encodePacked(_addressToString(student), ":", _addressToString(guardian))));
        emit StudentRegistered(student, guardian);
    }

    function enroll(uint256 moduleId) external {
        require(students[_msgSender()].active, "aluno nao registrado");
        Module storage m = modules[moduleId];
        require(m.id != 0, "modulo nao existe");
        require(m.active, "modulo inativo");
        for (uint256 i = 0; i < _enrolled[_msgSender()].length; i++) {
            require(_enrolled[_msgSender()][i] != moduleId, "ja matriculado");
        }
        _enrolled[_msgSender()].push(moduleId);
        emit Enrolled(_msgSender(), moduleId);
    }

    /// @notice Conclui módulo: emite certificado NFT e recompensa EDU.
    /// @dev Bônus de qualidade: considerado apenas se o módulo tiver nota média >= 4
    /// em >= 2 avaliações recentes (dentro da QUALITY_BONUS_WINDOW).
    function completeModule(uint256 moduleId) external {
        require(students[_msgSender()].active, "aluno nao registrado");
        _requireVerifiedIdentity(_msgSender());
        Module storage m = modules[moduleId];
        require(m.id != 0, "modulo nao existe");
        require(m.active, "modulo inativo");
        require(_isEnrolled(_msgSender(), moduleId), "nao matriculado");
        require(!hasCompleted[_msgSender()][moduleId], "ja concluiu");

        hasCompleted[_msgSender()][moduleId] = true;
        completedAt[_msgSender()][moduleId] = block.timestamp;
        m.completions++;
        teachers[m.teacher].studentCompletions++;
        students[_msgSender()].completionCount++;

        // Certificado onchain: id determinístico derivado de (módulo, aluno)
        uint256 certificateId = getCertificateId(moduleId, _msgSender());
        _mint(_msgSender(), certificateId, 1, "");
        certificateMeta[certificateId] = string(
            abi.encodePacked(
                '{"moduleId":',
                _uintToString(moduleId),
                ',"title":"',
                m.title,
                '","teacher":"',
                _addressToString(m.teacher),
                '","student":"',
                _addressToString(_msgSender()),
                '","date":',
                _uintToString(block.timestamp),
                "}"
            )
        );

        // Incentivo por conclusão + bônus por qualidade recente do módulo
        uint256 reward = rewardPerCompletion;
        uint256 bonus = _qualifiesForBonus(moduleId) ? bonusPerCompletion : 0;
        eduToken.mint(_msgSender(), reward + bonus);

        emit ModuleCompleted(_msgSender(), moduleId, certificateId, reward);
        if (bonus > 0) emit QualityBonusPaid(_msgSender(), moduleId, bonus);
    }

    /// ---------- Controle de qualidade do ensino ----------
    /// @notice Aluno avalia a qualidade de um módulo/professor (1 a 5).
    /// @dev Só é possível avaliar dentro da janela após a conclusão (avaliação recente).
    function assessQuality(uint256 moduleId, uint8 rating, string memory comment) external {
        require(students[_msgSender()].active, "aluno nao registrado");
        Module storage m = modules[moduleId];
        require(m.id != 0, "modulo nao existe");
        require(hasCompleted[_msgSender()][moduleId], "conclua o modulo antes de avaliar");
        require(!hasAssessed[_msgSender()][moduleId], "avaliacao ja enviada");
        require(rating >= 1 && rating <= MAX_RATING, "nota deve estar entre 1 e 5");
        require(bytes(comment).length <= MAX_COMMENT_LENGTH, "comentario muito longo");
        require(
            block.timestamp <= completedAt[_msgSender()][moduleId] + ASSESSMENT_WINDOW,
            "janela de avaliacao encerrada"
        );

        hasAssessed[_msgSender()][moduleId] = true;

        assessmentCounter++;
        Assessment storage a = assessments[assessmentCounter];
        a.student = _msgSender();
        a.moduleId = moduleId;
        a.rating = rating;
        a.comment = comment;
        a.timestamp = block.timestamp;

        m.assessmentCount++;
        m.assessmentSum += rating;
        _moduleAssessmentTimestamps[moduleId].push(block.timestamp);
        _moduleAssessmentRatings[moduleId].push(rating);

        Teacher storage t = teachers[m.teacher];
        t.assessmentCount++;
        t.assessmentSum += rating;

        emit QualityAssessed(moduleId, _msgSender(), rating, comment);
    }

    /// ---------- Confiabilidade do certificado (due process) ----------
    /// @notice Escola criadora solicita revogação; o certificado entra em APELO.
    /// @dev O NFT não é destruído (imutabilidade); o status público muda.
    function requestRevocation(address student, uint256 moduleId) external onlySchool {
        Module storage m = modules[moduleId];
        require(m.id != 0, "modulo nao existe");
        require(m.creator == _msgSender(), "somente a escola do modulo");
        require(hasCompleted[student][moduleId], "certificado nao existe");
        uint256 certificateId = getCertificateId(moduleId, student);
        CertificateState storage cs = certificateStates[certificateId];
        require(cs.revokeRequestedAt == 0, "revogacao ja solicitada");
        require(!cs.revoked, "certificado ja revogado");
        cs.revokeRequestedAt = block.timestamp;
        _audit(
            "CERTIFICADO_EM_APELO",
            string(abi.encodePacked(_addressToString(student), ":", _uintToString(moduleId)))
        );
        emit CertificateRevocationRequested(certificateId, student, moduleId);
    }

    /// @notice Aluno (ou responsável) contesta a revogação dentro da janela de apelo.
    function appealRevocation(address student, uint256 moduleId) external {
        require(hasCompleted[student][moduleId], "certificado nao existe");
        require(
            _msgSender() == student || students[student].guardian == _msgSender(),
            "somente o aluno ou responsavel"
        );
        uint256 certificateId = getCertificateId(moduleId, student);
        CertificateState storage cs = certificateStates[certificateId];
        require(cs.revokeRequestedAt != 0, "certificado nao esta em apelo");
        require(!cs.revoked, "certificado ja revogado");
        require(
            block.timestamp <= cs.revokeRequestedAt + REVOCATION_APPEAL_WINDOW,
            "janela de apelo encerrada"
        );
        cs.revokeRequestedAt = 0;
        _audit(
            "APELO_REGISTRADO",
            string(abi.encodePacked(_addressToString(student), ":", _uintToString(moduleId)))
        );
        emit CertificateAppealed(certificateId, student, moduleId);
    }

    /// @notice Após a janela de apelo, a revogação se torna definitiva.
    function finalizeRevocation(address student, uint256 moduleId) external onlySchool {
        Module storage m = modules[moduleId];
        require(m.id != 0, "modulo nao existe");
        require(m.creator == _msgSender(), "somente a escola do modulo");
        require(hasCompleted[student][moduleId], "certificado nao existe");
        uint256 certificateId = getCertificateId(moduleId, student);
        CertificateState storage cs = certificateStates[certificateId];
        require(cs.revokeRequestedAt != 0, "certificado nao esta em apelo");
        require(
            block.timestamp > cs.revokeRequestedAt + REVOCATION_APPEAL_WINDOW,
            "janela de apelo ainda aberta"
        );
        cs.revoked = true;
        cs.revokeRequestedAt = 0;
        _audit(
            "CERTIFICADO_REVOGADO",
            string(abi.encodePacked(_addressToString(student), ":", _uintToString(moduleId)))
        );
        emit CertificateRevoked(certificateId, student, moduleId);
    }

    /// ---------- Incentivos EDU ----------
    function setRewardPerCompletion(uint256 amount) external onlyOwner {
        rewardPerCompletion = amount;
        _audit("RECOMPENSA_ATUALIZADA", _uintToString(amount));
        emit RewardUpdated(amount);
    }

    function setBonusPerCompletion(uint256 amount) external onlyOwner {
        bonusPerCompletion = amount;
        _audit("BONUS_ATUALIZADO", _uintToString(amount));
        emit BonusUpdated(amount);
    }

    /// ---------- Consultas (transparência pública) ----------
    function getTeacherQuality(address teacher) external view returns (uint256 count, uint256 average) {
        Teacher storage t = teachers[teacher];
        return (t.assessmentCount, t.assessmentCount == 0 ? 0 : t.assessmentSum / t.assessmentCount);
    }

    function getModuleStats(uint256 moduleId) external view returns (
        uint256 completions,
        uint256 assessmentCount,
        uint256 averageRating
    ) {
        Module storage m = modules[moduleId];
        return (
            m.completions,
            m.assessmentCount,
            m.assessmentCount == 0 ? 0 : m.assessmentSum / m.assessmentCount
        );
    }

    function getCertificateId(uint256 moduleId, address student) public pure returns (uint256) {
        return uint256(keccak256(abi.encodePacked(moduleId, student)));
    }

    /// @notice Status do certificado:
    /// 0 = inexistente, 1 = ativo, 2 = revogado, 3 = em apelo, 4 = expirado.
    function getCertificateStatus(address student, uint256 moduleId) public view returns (uint8) {
        if (!hasCompleted[student][moduleId]) return 0;
        uint256 certificateId = getCertificateId(moduleId, student);
        CertificateState storage cs = certificateStates[certificateId];
        if (cs.revoked) return 2;
        if (cs.revokeRequestedAt != 0) return 3;
        if (block.timestamp > completedAt[student][moduleId] + CERTIFICATE_VALIDITY) return 4;
        return 1;
    }

    /// @notice Certificado é válido apenas quando o status público é ATIVO.
    function verifyCertificate(address student, uint256 moduleId) external view returns (bool) {
        return getCertificateStatus(student, moduleId) == 1;
    }

    function getAuditCount() external view returns (uint256) {
        return auditCount;
    }

    function getAudit(uint256 index) external view returns (
        address actor,
        string memory action,
        string memory detail,
        uint256 timestamp
    ) {
        AuditEntry storage a = audit[index];
        return (a.actor, a.action, a.detail, a.timestamp);
    }

    function getEnrolledCount(address student) external view returns (uint256) {
        return _enrolled[student].length;
    }

    function getEnrolledModule(address student, uint256 index) external view returns (uint256) {
        return _enrolled[student][index];
    }

    function modulesCount() external view returns (uint256) {
        return moduleCounter;
    }

    function assessmentsCount() external view returns (uint256) {
        return assessmentCounter;
    }

    /// ---------- Auditoria interna ----------
    function _audit(string memory action, string memory detail) internal {
        auditCount++;
        AuditEntry storage a = audit[auditCount];
        a.actor = _msgSender();
        a.action = action;
        a.detail = detail;
        a.timestamp = block.timestamp;
        emit AuditRecorded(_msgSender(), action, detail, a.timestamp);
    }

    /// ---------- Utilitários ----------
    function _isEnrolled(address student, uint256 moduleId) internal view returns (bool) {
        uint256 len = _enrolled[student].length;
        for (uint256 i = 0; i < len; i++) {
            if (_enrolled[student][i] == moduleId) return true;
        }
        return false;
    }

    function _isKnownActor(address who) internal view returns (bool) {
        if (who == owner()) return true;
        if (schools[who]) return true;
        if (isTeacher[who]) return true;
        return students[who].active;
    }

    /// @notice Bônus de qualidade considera apenas avaliações recentes (janela).
    function _qualifiesForBonus(uint256 moduleId) internal view returns (bool) {
        uint256 windowStart = block.timestamp > QUALITY_BONUS_WINDOW
            ? block.timestamp - QUALITY_BONUS_WINDOW
            : 0;
        uint256 count;
        uint256 sum;
        uint256 len = _moduleAssessmentTimestamps[moduleId].length;
        for (uint256 i = 0; i < len; i++) {
            if (_moduleAssessmentTimestamps[moduleId][i] >= windowStart) {
                count++;
                sum += _moduleAssessmentRatings[moduleId][i];
            }
        }
        return count >= QUALITY_BONUS_MIN_ASSESSMENTS && sum >= count * QUALITY_BONUS_THRESHOLD;
    }

    function _uintToString(uint256 value) internal pure returns (string memory) {
        if (value == 0) return "0";
        uint256 tmp = value;
        uint256 digits;
        while (tmp != 0) {
            digits++;
            tmp /= 10;
        }
        bytes memory buffer = new bytes(digits);
        while (value != 0) {
            digits--;
            buffer[digits] = bytes1(uint8(48 + (value % 10)));
            value /= 10;
        }
        return string(buffer);
    }

    function _addressToString(address addr) internal pure returns (string memory) {
        bytes memory hexChars = "0123456789abcdef";
        bytes memory str = new bytes(42);
        str[0] = bytes1("0");
        str[1] = bytes1("x");
        bytes20 value = bytes20(addr);
        for (uint256 i = 0; i < 20; i++) {
            str[2 + i * 2] = hexChars[uint8(value[i]) >> 4];
            str[3 + i * 2] = hexChars[uint8(value[i]) & 0x0f];
        }
        return string(str);
    }
}
