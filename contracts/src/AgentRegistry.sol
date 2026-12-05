// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {Strings} from "@openzeppelin/contracts/utils/Strings.sol";
import {AgentTokenFactory} from "./AgentTokenFactory.sol";

interface IENS {
    function owner(bytes32 node) external view returns (address);
    function setSubnodeRecord(bytes32 node, bytes32 label, address owner, address resolver, uint64 ttl) external;
}

/// Agents + resolvers registry. Owns `<parent>` in ENS, mints subnames under
/// agents./resolvers./tasks., and is itself the ENS resolver for them
/// (ENSv2 EAC fallback: per-record write permissions, see docs/spikes/ens.md).
contract AgentRegistry is Ownable {
    using Strings for uint256;
    using Strings for address;

    IENS public immutable ens;
    bytes32 public immutable parentNode;
    bytes32 public immutable agentsNode;
    bytes32 public immutable resolversNode;
    bytes32 public immutable tasksNode;
    AgentTokenFactory public factory;
    mapping(address => bool) public writers; // escrow, staking

    struct Agent {
        address owner; // developer EOA
        address wallet; // Bloxchain account, receives payouts
        address runtime; // agent runtime key
        address token;
        bytes32 poolId;
        bytes32 node;
        uint8 reputation; // 0..100
        string label;
    }

    Agent[] internal _agents; // id = index + 1
    mapping(address => uint256) public agentOfToken;
    mapping(bytes32 => uint256) public agentOfNode;
    mapping(uint256 => mapping(address => bool)) internal _operators;
    mapping(address => bytes32) public resolverNode; // resolver wallet -> node

    // ENS records
    mapping(bytes32 => address) internal _addr;
    mapping(bytes32 => mapping(string => string)) internal _text;

    event AgentRegistered(uint256 indexed id, string label, bytes32 node, address owner, address wallet, address token, bytes32 poolId);
    event ResolverRegistered(address indexed wallet, string label, bytes32 node);
    event TaskNamed(uint256 indexed taskId, bytes32 node);
    event OperatorSet(uint256 indexed id, address indexed operator, bool enabled);
    event ReputationSet(uint256 indexed id, uint8 reputation);
    // ENS resolver events
    event AddrChanged(bytes32 indexed node, address a);
    event TextChanged(bytes32 indexed node, string indexed indexedKey, string key, string value);

    error Unauthorized();
    error Taken();

    constructor(address ens_, bytes32 parentNode_, address owner_) Ownable(owner_) {
        ens = IENS(ens_);
        parentNode = parentNode_;
        agentsNode = _sub(parentNode_, "agents");
        resolversNode = _sub(parentNode_, "resolvers");
        tasksNode = _sub(parentNode_, "tasks");
    }

    /// Needs ENS owner(parent) == this. Creates agents./resolvers./tasks.
    function init(address factory_, address escrow, address staking) external onlyOwner {
        factory = AgentTokenFactory(factory_);
        writers[escrow] = true;
        writers[staking] = true;
        ens.setSubnodeRecord(parentNode, keccak256("agents"), address(this), address(this), 0);
        ens.setSubnodeRecord(parentNode, keccak256("resolvers"), address(this), address(this), 0);
        ens.setSubnodeRecord(parentNode, keccak256("tasks"), address(this), address(this), 0);
    }

    // ---------------- agents ----------------

    function registerAgent(
        string calldata label,
        string calldata symbol,
        address wallet,
        address runtime,
        string calldata a2a,
        string calldata skills
    ) external returns (uint256 id) {
        bytes32 node = _mint(agentsNode, label);
        if (agentOfNode[node] != 0) revert Taken();
        (address token, bytes32 poolId) = factory.createAgentToken(string.concat(label, " agent"), symbol, wallet);
        _agents.push(Agent(msg.sender, wallet, runtime, token, poolId, node, 50, label));
        id = _agents.length;
        agentOfNode[node] = id;
        agentOfToken[token] = id;
        _operators[id][msg.sender] = true;
        _operators[id][runtime] = true;
        _operators[id][wallet] = true;

        _setAddr(node, wallet);
        _setText(node, "role", "agent");
        _setText(node, "a2a", a2a);
        _setText(node, "skills", skills);
        _setText(node, "token", token.toHexString());
        _setText(node, "pool", uint256(poolId).toHexString(32));
        _setText(node, "pay.asset", address(factory.usdc()).toHexString());
        _setText(node, "reputation", "50");
        _setText(node, "status", "active");
        _setText(node, "version", "1");
        emit AgentRegistered(id, label, node, msg.sender, wallet, token, poolId);
    }

    /// Operators (insider set for hook lock). Owner-only.
    function setOperator(uint256 id, address op, bool on) external {
        Agent storage a = _agents[id - 1];
        if (msg.sender != a.owner) revert Unauthorized();
        _operators[id][op] = on;
        emit OperatorSet(id, op, on);
    }

    function setReputation(uint256 id, uint8 rep) external {
        if (!writers[msg.sender] && msg.sender != owner()) revert Unauthorized();
        if (rep > 100) rep = 100;
        _agents[id - 1].reputation = rep;
        _setText(_agents[id - 1].node, "reputation", uint256(rep).toString());
        emit ReputationSet(id, rep);
    }

    function agent(uint256 id) external view returns (Agent memory) {
        return _agents[id - 1];
    }

    function agentCount() external view returns (uint256) {
        return _agents.length;
    }

    function reputation(uint256 id) external view returns (uint8) {
        return _agents[id - 1].reputation;
    }

    function isOperator(uint256 id, address a) external view returns (bool) {
        return _operators[id][a];
    }

    // ---------------- resolvers + tasks ----------------

    function registerResolver(string calldata label, address wallet) external returns (bytes32 node) {
        node = _mint(resolversNode, label);
        if (_addr[node] != address(0) || resolverNode[wallet] != 0) revert Taken();
        resolverNode[wallet] = node;
        _setAddr(node, wallet);
        _setText(node, "role", "resolver");
        emit ResolverRegistered(wallet, label, node);
    }

    function mintTask(uint256 taskId, bytes32 specHash, address creator) external returns (bytes32 node) {
        if (!writers[msg.sender]) revert Unauthorized();
        node = _mint(tasksNode, string.concat("task-", taskId.toString()));
        _setAddr(node, creator);
        _setText(node, "spec", uint256(specHash).toHexString(32));
        _setText(node, "status", "funded");
        emit TaskNamed(taskId, node);
    }

    function taskNode(uint256 taskId) public view returns (bytes32) {
        return _sub(tasksNode, string.concat("task-", taskId.toString()));
    }

    // ---------------- ENS resolver ----------------

    /// EAC fallback: platform (owner/writers) writes any key; agent owner/runtime only a2a, skills, version.
    function setText(bytes32 node, string calldata key, string calldata value) external {
        if (!writers[msg.sender] && msg.sender != owner()) {
            uint256 id = agentOfNode[node];
            if (id == 0) revert Unauthorized();
            Agent storage a = _agents[id - 1];
            bytes32 k = keccak256(bytes(key));
            bool agentKey = k == keccak256("a2a") || k == keccak256("skills") || k == keccak256("version");
            if (!agentKey || (msg.sender != a.owner && msg.sender != a.runtime)) revert Unauthorized();
        }
        _setText(node, key, value);
    }

    function addr(bytes32 node) external view returns (address payable) {
        return payable(_addr[node]);
    }

    function addr(bytes32 node, uint256 coinType) external view returns (bytes memory) {
        return coinType == 60 ? abi.encodePacked(_addr[node]) : bytes("");
    }

    function text(bytes32 node, string calldata key) external view returns (string memory) {
        return _text[node][key];
    }

    function supportsInterface(bytes4 id) external pure returns (bool) {
        return id == 0x01ffc9a7 || id == 0x3b3b57de || id == 0xf1cb7e06 || id == 0x59d1d43c;
    }

    // ---------------- internal ----------------

    function _mint(bytes32 parent, string memory label) internal returns (bytes32) {
        ens.setSubnodeRecord(parent, keccak256(bytes(label)), address(this), address(this), 0);
        return _sub(parent, label);
    }

    function _sub(bytes32 parent, string memory label) internal pure returns (bytes32) {
        return keccak256(abi.encodePacked(parent, keccak256(bytes(label))));
    }

    function _setAddr(bytes32 node, address a) internal {
        _addr[node] = a;
        emit AddrChanged(node, a);
    }

    function _setText(bytes32 node, string memory key, string memory value) internal {
        _text[node][key] = value;
        emit TextChanged(node, key, key, value);
    }
}
