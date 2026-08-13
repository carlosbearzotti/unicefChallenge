// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import "@openzeppelin/contracts/access/Ownable.sol";

/// @title ClaimTopicsRegistry
/// @dev Registro dos tópicos de claim que concedem direito a receber/transferir tokens.
/// Ex.: TOPIC_1 = ALUNO_ATIVO, TOPIC_2 = APROVADO_KYC. Apenas a Diretoria (owner) altera.
contract ClaimTopicsRegistry is Ownable {
    uint256[] private _claimTopics;
    mapping(uint256 => bool) private _hasClaimTopic;

    event ClaimTopicAdded(uint256 indexed claimTopic);
    event ClaimTopicRemoved(uint256 indexed claimTopic);

    constructor() Ownable(msg.sender) {}

    function addClaimTopic(uint256 claimTopic) external onlyOwner {
        require(!_hasClaimTopic[claimTopic], "ClaimTopicsRegistry: topico ja existente");
        _claimTopics.push(claimTopic);
        _hasClaimTopic[claimTopic] = true;
        emit ClaimTopicAdded(claimTopic);
    }

    function removeClaimTopic(uint256 claimTopic) external onlyOwner {
        require(_hasClaimTopic[claimTopic], "ClaimTopicsRegistry: topico nao existe");
        for (uint256 i = 0; i < _claimTopics.length; i++) {
            if (_claimTopics[i] == claimTopic) {
                _claimTopics[i] = _claimTopics[_claimTopics.length - 1];
                _claimTopics.pop();
                break;
            }
        }
        _hasClaimTopic[claimTopic] = false;
        emit ClaimTopicRemoved(claimTopic);
    }

    function getClaimTopics() external view returns (uint256[] memory) {
        return _claimTopics;
    }
}
