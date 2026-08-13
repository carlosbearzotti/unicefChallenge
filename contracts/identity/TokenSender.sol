// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import "@openzeppelin/contracts/access/Ownable.sol";
import "../EduToken.sol";

/// @title TokenSender
/// @dev Transferências com time-lock do T-REX (delay de 24h). Incluído no projeto porém
/// desativado por padrão: a Diretoria só o ativa via EduToken.setTokenSender().
contract TokenSender is Ownable {
    uint256 public constant TRANSFER_DELAY = 24 hours;

    struct TransferRequest {
        address from;
        address to;
        uint256 value;
        uint256 expiryTime;
        bytes data;
        uint256 createdAt;
        bool isActive;
    }

    EduToken public token;
    mapping(bytes32 => TransferRequest) private _transferRequests;

    event TransferWithTimeLock(bytes32 indexed requestId, address indexed from, address indexed to, uint256 value);
    event TransferExecuted(bytes32 indexed requestId, address indexed from, address indexed to, uint256 value);

    constructor(address token_) Ownable(msg.sender) {
        require(token_ != address(0), "endereco invalido");
        token = EduToken(token_);
    }

    function setToken(address token_) external onlyOwner {
        require(token_ != address(0), "endereco invalido");
        token = EduToken(token_);
    }

    function _requestId(address from, address to, uint256 value) internal pure returns (bytes32) {
        return keccak256(abi.encodePacked(from, to, value));
    }

    /// @notice Agenda uma transferência com time-lock. O valor é travado no contrato por 24h.
    function transferWithTimeLock(
        address from,
        address to,
        uint256 value,
        uint256 expiryTime,
        bytes calldata data
    ) external onlyOwner returns (bytes32) {
        require(from != address(0), "remetente invalido");
        require(to != address(0), "destinatario invalido");
        require(value > 0, "valor invalido");
        require(expiryTime > block.timestamp + TRANSFER_DELAY, "tempo de expiracao invalido");
        bytes32 requestId = _requestId(from, to, value);
        require(!_transferRequests[requestId].isActive, "transferencia ja existente");
        (bool can, bytes1 code) = token.canTransfer(to);
        require(can, TREXErrors.message(code));
        token.transferFrom(from, address(this), value);
        _transferRequests[requestId] = TransferRequest(from, to, value, expiryTime, data, block.timestamp, true);
        emit TransferWithTimeLock(requestId, from, to, value);
        return requestId;
    }

    /// @notice Executa a transferência após o time-lock (24h).
    function transfer(address from, address to, uint256 value) external onlyOwner returns (bytes32) {
        bytes32 requestId = _requestId(from, to, value);
        TransferRequest storage request = _transferRequests[requestId];
        require(request.isActive, "transferencia nao encontrada");
        require(block.timestamp >= request.createdAt + TRANSFER_DELAY, "transferencia ainda em time-lock");
        require(block.timestamp <= request.expiryTime, "transferencia vencida");
        request.isActive = false;
        token.transfer(to, value);
        emit TransferExecuted(requestId, from, to, value);
        return requestId;
    }

    /// @notice Cancela uma transferência em time-lock devolvendo o saldo ao remetente.
    function revoke(address from, address to, uint256 value) external onlyOwner returns (bool) {
        bytes32 requestId = _requestId(from, to, value);
        TransferRequest storage request = _transferRequests[requestId];
        require(request.isActive, "transferencia nao encontrada");
        request.isActive = false;
        token.transfer(from, value);
        return true;
    }

    function getTransferRequest(address from, address to, uint256 value) external view returns (
        address requestFrom,
        address requestTo,
        uint256 requestValue,
        uint256 expiryTime,
        uint256 createdAt,
        bool isActive
    ) {
        TransferRequest storage r = _transferRequests[_requestId(from, to, value)];
        return (r.from, r.to, r.value, r.expiryTime, r.createdAt, r.isActive);
    }
}
