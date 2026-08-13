// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

/// @title TREXErrors
/// @dev Constantes de erro do T-REX (bytes1) devolvidas por canTransfer() e mensagens em português.
library TREXErrors {
    bytes1 public constant CL_VERIFIED_AND_TRANSFERABLE = bytes1(0x01);
    bytes1 public constant CL_NON_VERIFIED = bytes1(0x02);
    bytes1 public constant CL_IDENTITY_NOT_REGISTERED = bytes1(0x03);
    bytes1 public constant CL_CLAIM_NOT_PRESENT = bytes1(0x04);
    bytes1 public constant CL_ISSUER_NOT_TRUSTED = bytes1(0x05);
    bytes1 public constant CL_TRANSFER_EXPIRED = bytes1(0x06);
    bytes1 public constant CL_TRANSFER_ALREADY_EXISTS = bytes1(0x07);
    bytes1 public constant CL_TRANSFER_NOT_FOUND = bytes1(0x08);
    bytes1 public constant CL_NOTHING_TO_CLAIM = bytes1(0x09);

    /// @notice Converte um error code em mensagem de erro (português, sem acentos).
    function message(bytes1 code) internal pure returns (string memory) {
        if (code == CL_NON_VERIFIED) return "destinatario nao possui identidade verificada";
        if (code == CL_IDENTITY_NOT_REGISTERED) return "identidade nao registrada";
        if (code == CL_CLAIM_NOT_PRESENT) return "claim de identidade ausente";
        if (code == CL_ISSUER_NOT_TRUSTED) return "emissor nao confiavel para o topico";
        if (code == CL_TRANSFER_EXPIRED) return "transferencia vencida";
        if (code == CL_TRANSFER_ALREADY_EXISTS) return "transferencia ja existente";
        if (code == CL_TRANSFER_NOT_FOUND) return "transferencia nao encontrada";
        if (code == CL_NOTHING_TO_CLAIM) return "nada a resgatar";
        return "identidade nao verificada";
    }
}
