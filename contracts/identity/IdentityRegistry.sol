// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import "@openzeppelin/contracts/access/Ownable.sol";
import "./ClaimTopicsRegistry.sol";
import "./TrustedIssuersRegistry.sol";
import "./ONCHAINID.sol";

/// @title IdentityRegistry
/// @dev Mapeia carteiras para seus contratos ONCHAINID e valida a conformidade ERC-3643:
/// uma carteira é verificada quando possui um claim emitido por um emissor confiável
/// (a Diretoria) para algum tópico registrado no ClaimTopicsRegistry.
contract IdentityRegistry is Ownable {
    ClaimTopicsRegistry public claimTopicsRegistry;
    TrustedIssuersRegistry public trustedIssuersRegistry;

    mapping(address => address) private _identities; // carteira => ONCHAINID
    mapping(address => bool) private _verifiedAddresses;

    event IdentityRegistered(address indexed investorAddress, address indexed identityContract);
    event IdentityRemoved(address indexed investorAddress);
    event ClaimTopicsRegistryUpdated(address indexed claimTopicsRegistry);
    event TrustedIssuersRegistryUpdated(address indexed trustedIssuersRegistry);

    constructor() Ownable(msg.sender) {}

    modifier onlyDirector() {
        require(msg.sender == owner(), "IdentityRegistry: somente a diretoria");
        _;
    }

    function setClaimTopicsRegistry(address registry) external onlyDirector {
        require(registry != address(0), "endereco invalido");
        claimTopicsRegistry = ClaimTopicsRegistry(registry);
        emit ClaimTopicsRegistryUpdated(registry);
    }

    function setTrustedIssuersRegistry(address registry) external onlyDirector {
        require(registry != address(0), "endereco invalido");
        trustedIssuersRegistry = TrustedIssuersRegistry(registry);
        emit TrustedIssuersRegistryUpdated(registry);
    }

    function registerIdentity(address userAddress, address identityContract) external onlyDirector {
        _registerIdentity(userAddress, identityContract);
    }

    function registerIdentities(address[] calldata userAddresses, address[] calldata identityContracts) external onlyDirector {
        require(userAddresses.length == identityContracts.length, "listas com tamanhos diferentes");
        for (uint256 i = 0; i < userAddresses.length; i++) {
            _registerIdentity(userAddresses[i], identityContracts[i]);
        }
    }

    function _registerIdentity(address userAddress, address identityContract) internal {
        require(userAddress != address(0), "endereco invalido");
        require(identityContract != address(0), "contrato de identidade invalido");
        _identities[userAddress] = identityContract;
        _verifiedAddresses[userAddress] = true;
        emit IdentityRegistered(userAddress, identityContract);
    }

    function removeIdentity(address userAddress) external onlyDirector {
        require(_verifiedAddresses[userAddress], "identidade nao registrada");
        delete _identities[userAddress];
        _verifiedAddresses[userAddress] = false;
        emit IdentityRemoved(userAddress);
    }

    /// @notice Carteira verificada: registrada e com claim válido de emissor confiável.
    function isVerified(address userAddress) public view returns (bool) {
        if (!_verifiedAddresses[userAddress]) return false;
        address identityAddress = _identities[userAddress];
        if (identityAddress == address(0)) return false;
        return _hasValidClaim(identityAddress);
    }

    /// @notice Mesma checagem, mas restrita a uma carteira com um ONCHAINID específico.
    function isVerifiedFor(address userAddress, address identityContract) external view returns (bool) {
        return _identities[userAddress] == identityContract && isVerified(userAddress);
    }

    function identity(address userAddress) external view returns (address) {
        return _identities[userAddress];
    }

    function contains(address userAddress) external view returns (bool) {
        return _verifiedAddresses[userAddress];
    }

    function _hasValidClaim(address identityAddress) internal view returns (bool) {
        ONCHAINID onchainid = ONCHAINID(identityAddress);
        uint256[] memory topics = claimTopicsRegistry.getClaimTopics();
        for (uint256 i = 0; i < topics.length; i++) {
            bytes32[] memory claimIds = onchainid.getClaimIdsByType(topics[i]);
            for (uint256 j = 0; j < claimIds.length; j++) {
                (, , address issuer, , , ) = onchainid.getClaim(claimIds[j]);
                if (issuer != address(0) && trustedIssuersRegistry.isTrustedIssuer(issuer, topics[i])) {
                    return true;
                }
            }
        }
        return false;
    }
}
