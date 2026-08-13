// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

/// @title ONCHAINID
/// @dev Identidade onchain (ERC-734 gerência de chaves + ERC-735 claims).
/// A Diretoria (emissor confiável) emite claims de verificação (ex.: ALUNO_ATIVO, APROVADO_KYC)
/// para que a IdentityRegistry valide a carteira no ecossistema ERC-3643.
contract ONCHAINID {
    enum KeyPurpose {
        MANAGEMENT,
        ACTION,
        CLAIM,
        ENCRYPTION
    }

    struct Key {
        uint256[] purposes;
        uint256 keyType;
        bytes32 key;
    }

    struct Claim {
        uint256 topic;
        uint256 scheme;
        address issuer;
        bytes signature;
        bytes data;
        string uri;
    }

    // ERC-734
    mapping(bytes32 => Key) private _keys;
    mapping(uint256 => bytes32[]) private _keysByPurpose;

    // ERC-735
    mapping(bytes32 => Claim) private _claims;
    mapping(uint256 => bytes32[]) private _claimsByTopic;

    event KeyAdded(bytes32 indexed key, uint256 indexed purpose, uint256 keyType);
    event KeyRemoved(bytes32 indexed key, uint256 indexed purpose, uint256 keyType);
    event ClaimAdded(bytes32 indexed claimId, uint256 indexed topic, uint256 scheme, address indexed issuer, string uri);
    event ClaimRemoved(bytes32 indexed claimId, uint256 indexed topic, uint256 scheme, address indexed issuer, string uri);
    event ClaimChanged(bytes32 indexed claimId, uint256 indexed topic, uint256 scheme, address indexed issuer, string uri);

    modifier onlyManagementKey() {
        require(keyHasPurpose(keccak256(abi.encodePacked(msg.sender)), uint256(KeyPurpose.MANAGEMENT)), "ONCHAINID: nao autorizado");
        _;
    }

    constructor() {
        _addKey(keccak256(abi.encodePacked(msg.sender)), uint256(KeyPurpose.MANAGEMENT), 1);
    }

    // ------------------------------------------------------ ERC-734 (chaves)

    function keyHasPurpose(bytes32 key, uint256 purpose) public view returns (bool) {
        uint256[] storage purposes = _keys[key].purposes;
        for (uint256 i = 0; i < purposes.length; i++) {
            if (purposes[i] == purpose) return true;
        }
        return false;
    }

    function getKey(bytes32 key) external view returns (uint256[] memory, uint256, bytes32) {
        return (_keys[key].purposes, _keys[key].keyType, _keys[key].key);
    }

    function getKeysByPurpose(uint256 purpose) external view returns (bytes32[] memory) {
        return _keysByPurpose[purpose];
    }

    function addKey(bytes32 key, uint256 purpose, uint256 keyType) external onlyManagementKey returns (bool) {
        require(key != bytes32(0), "ONCHAINID: chave invalida");
        require(!keyHasPurpose(key, purpose), "ONCHAINID: chave ja existente");
        _addKey(key, purpose, keyType);
        emit KeyAdded(key, purpose, keyType);
        return true;
    }

    function removeKey(bytes32 key, uint256 purpose) external onlyManagementKey returns (bool) {
        require(keyHasPurpose(key, purpose), "ONCHAINID: chave nao existe");
        _removeKey(key, purpose);
        emit KeyRemoved(key, purpose, _keys[key].keyType);
        return true;
    }

    function _addKey(bytes32 key, uint256 purpose, uint256 keyType) internal {
        _keys[key].purposes.push(purpose);
        _keys[key].keyType = keyType;
        _keys[key].key = key;
        _keysByPurpose[purpose].push(key);
    }

    function _removeKey(bytes32 key, uint256 purpose) internal {
        uint256[] storage purposes = _keys[key].purposes;
        for (uint256 i = 0; i < purposes.length; i++) {
            if (purposes[i] == purpose) {
                purposes[i] = purposes[purposes.length - 1];
                purposes.pop();
                break;
            }
        }
    }

    // ------------------------------------------------------ ERC-735 (claims)

    function getClaim(bytes32 claimId) public view returns (
        uint256 topic,
        uint256 scheme,
        address issuer,
        bytes memory signature,
        bytes memory data,
        string memory uri
    ) {
        Claim storage c = _claims[claimId];
        return (c.topic, c.scheme, c.issuer, c.signature, c.data, c.uri);
    }

    function getClaimIdsByType(uint256 topic) external view returns (bytes32[] memory) {
        return _claimsByTopic[topic];
    }

    function addClaim(
        uint256 topic,
        uint256 scheme,
        address issuer,
        bytes calldata signature,
        bytes calldata data,
        string calldata uri
    ) external onlyManagementKey returns (bytes32) {
        bytes32 claimId = keccak256(abi.encodePacked(topic, issuer));
        bool exists = _claims[claimId].issuer != address(0);
        if (!exists) _claimsByTopic[topic].push(claimId);
        _claims[claimId] = Claim(topic, scheme, issuer, signature, data, uri);
        if (exists) emit ClaimChanged(claimId, topic, scheme, issuer, uri);
        else emit ClaimAdded(claimId, topic, scheme, issuer, uri);
        return claimId;
    }

    function removeClaim(bytes32 claimId) external onlyManagementKey returns (bool) {
        Claim storage c = _claims[claimId];
        require(c.issuer != address(0), "ONCHAINID: claim nao existe");
        emit ClaimRemoved(claimId, c.topic, c.scheme, c.issuer, c.uri);
        _removeClaimFromTopic(c.topic, claimId);
        delete _claims[claimId];
        return true;
    }

    function _removeClaimFromTopic(uint256 topic, bytes32 claimId) internal {
        bytes32[] storage ids = _claimsByTopic[topic];
        for (uint256 i = 0; i < ids.length; i++) {
            if (ids[i] == claimId) {
                ids[i] = ids[ids.length - 1];
                ids.pop();
                break;
            }
        }
    }
}
