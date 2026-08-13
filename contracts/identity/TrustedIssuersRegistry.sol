// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import "@openzeppelin/contracts/access/Ownable.sol";

/// @title TrustedIssuersRegistry
/// @dev Registro dos emissores confiáveis de claims (a Diretoria) e dos tópicos que cada
/// emissor pode atestar. Apenas a Diretoria (owner) altera.
contract TrustedIssuersRegistry is Ownable {
    struct TrustedIssuer {
        uint256[] claimTopics;
        bool trustedForAllClaimTopics;
    }

    mapping(address => TrustedIssuer) private _trustedIssuers;
    address[] private _trustedIssuersList;

    event TrustedIssuerAdded(address indexed trustedIssuer, uint256[] claimTopics);
    event TrustedIssuerRemoved(address indexed trustedIssuer);

    constructor() Ownable(msg.sender) {}

    function addTrustedIssuer(address trustedIssuer, uint256[] calldata claimTopics) external onlyOwner {
        require(trustedIssuer != address(0), "TrustedIssuersRegistry: emissor invalido");
        require(_trustedIssuers[trustedIssuer].claimTopics.length == 0, "TrustedIssuersRegistry: emissor ja cadastrado");
        _trustedIssuers[trustedIssuer] = TrustedIssuer(claimTopics, false);
        _trustedIssuersList.push(trustedIssuer);
        emit TrustedIssuerAdded(trustedIssuer, claimTopics);
    }

    function removeTrustedIssuer(address trustedIssuer) external onlyOwner {
        require(_trustedIssuers[trustedIssuer].claimTopics.length > 0, "TrustedIssuersRegistry: emissor nao cadastrado");
        delete _trustedIssuers[trustedIssuer];
        for (uint256 i = 0; i < _trustedIssuersList.length; i++) {
            if (_trustedIssuersList[i] == trustedIssuer) {
                _trustedIssuersList[i] = _trustedIssuersList[_trustedIssuersList.length - 1];
                _trustedIssuersList.pop();
                break;
            }
        }
        emit TrustedIssuerRemoved(trustedIssuer);
    }

    function isTrustedIssuer(address issuer) external view returns (bool) {
        return _trustedIssuers[issuer].claimTopics.length > 0 || _trustedIssuers[issuer].trustedForAllClaimTopics;
    }

    function isTrustedIssuer(address issuer, uint256 claimTopic) external view returns (bool) {
        TrustedIssuer storage ti = _trustedIssuers[issuer];
        if (ti.trustedForAllClaimTopics) return true;
        for (uint256 i = 0; i < ti.claimTopics.length; i++) {
            if (ti.claimTopics[i] == claimTopic) return true;
        }
        return false;
    }

    function getTrustedIssuers() external view returns (address[] memory) {
        return _trustedIssuersList;
    }

    function getTrustedIssuerClaimTopics(address trustedIssuer) external view returns (uint256[] memory) {
        return _trustedIssuers[trustedIssuer].claimTopics;
    }
}
