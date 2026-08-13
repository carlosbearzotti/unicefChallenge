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
 * Também implementa ERC-20 Permit (EIP-2612) para autorizações gasless: o relayer
 * pode submeter transferências pagando o gás pela Diretoria.
 */
contract EduToken is ERC20, ERC20Permit, Ownable, Pausable {
    /// @notice Teto de emissão total de EDU.
    uint256 public constant MAX_SUPPLY = 100_000_000 * 10 ** 18;

    address public minter;

    /// @notice Registro de identidade ERC-3643 que valida destinatários.
    IdentityRegistry public identityRegistry;

    /// @notice TokenSender (time-lock) incluído porém desativado por padrão (address(0)).
    address public tokenSender;

    event MinterUpdated(address indexed minter);
    event IdentityRegistryUpdated(address indexed identityRegistry);
    event TokenSenderUpdated(address indexed tokenSender);
    event TokenPaused();
    event TokenUnpaused();

    constructor() ERC20("EduToken", "EDU") ERC20Permit("EduToken") Ownable(msg.sender) {}

    modifier onlyMinter() {
        require(msg.sender == minter, "EduToken: nao autorizado");
        _;
    }

    /// @notice Define quem pode cunhar EDU (deve ser o contrato EducaChain).
    function setMinter(address account) external onlyOwner {
        require(account != address(0), "endereco invalido");
        minter = account;
        emit MinterUpdated(account);
    }

    /// @notice Vincula o registro de identidade ERC-3643 que aplica compliance.
    function setIdentityRegistry(address registry) external onlyOwner {
        require(registry != address(0), "endereco invalido");
        identityRegistry = IdentityRegistry(registry);
        emit IdentityRegistryUpdated(registry);
    }

    /// @notice Ativa (ou desativa, passando address(0)) o TokenSender com time-lock.
    function setTokenSender(address sender) external onlyOwner {
        tokenSender = sender;
        emit TokenSenderUpdated(sender);
    }

    /// @notice Pausa de emergência da Diretoria.
    function pause() external onlyOwner {
        _pause();
        emit TokenPaused();
    }

    function unpause() external onlyOwner {
        _unpause();
        emit TokenUnpaused();
    }

    /// @notice Consulta de conformidade ERC-3643 (canTransfer): retorna se a carteira pode
    /// receber EDU e o error code (bytes1) caso contrário. Mensagem via TREXErrors.message().
    function canTransfer(address to) public view returns (bool, bytes1) {
        if (to == address(0)) return (false, TREXErrors.CL_IDENTITY_NOT_REGISTERED);
        if (address(identityRegistry) == address(0)) return (true, TREXErrors.CL_VERIFIED_AND_TRANSFERABLE);
        if (!identityRegistry.contains(to)) return (false, TREXErrors.CL_IDENTITY_NOT_REGISTERED);
        if (!identityRegistry.isVerified(to)) return (false, TREXErrors.CL_NON_VERIFIED);
        return (true, TREXErrors.CL_VERIFIED_AND_TRANSFERABLE);
    }

    /// @notice Cunha EDU para um destinatário (somente o minter), com compliance.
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
        // Em transferências entre carteiras, o remetente também precisa de identidade.
        if (from != address(0) && from != address(tokenSender)) {
            (bool can, bytes1 code) = canTransfer(from);
            require(can, TREXErrors.message(code));
        }
        super._update(from, to, value);
    }
}
