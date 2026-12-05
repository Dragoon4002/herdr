// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {Strings} from "@openzeppelin/contracts/utils/Strings.sol";
import {AgentTokenFactory} from "./AgentTokenFactory.sol";

/// ENSv2 (Sepolia) shapes; ABIs match the deployed implementations, not contracts-v2 main
struct Grant {
    address account;
    uint256 roleBitmap;
}

interface IVerifiableFactory {
    function deployProxy(address implementation, uint256 salt, bytes calldata data) external returns (address);
}

interface IUserRegistry {
    function initialize(Grant[] calldata grants) external;
    function register(string calldata label, address owner, address registry, address resolver, uint256 roleBitmap, uint64 expiry)
        external;
    function setParent(address parent, string calldata label) external;
}

interface IPermissionedResolver {
    function initialize(Grant[] calldata grants, bytes[] calldata calls) external;
    function setText(bytes calldata name, string calldata key, string calldata value) external;
    function setAddress(bytes calldata name, uint256 coinType, bytes calldata addressBytes) external;
    function grantSetterRoles(bytes calldata setter, address account) external;
}

struct EnsV2 {
    address factory; // VerifiableFactory
    address userRegistryImpl;
    address resolverImpl; // PermissionedResolver
    address ethRegistry; // holds <parent>.eth
}

/// Subnames under <parent>.eth as ENSv2 UserRegistry tokens held by this contract:
/// agents.<parent>, resolvers.<parent>, tasks.<parent> registries; each agent gets its own PermissionedResolver
/// (setter roles are resolver-wide, so per-agent instances scope runtime-key writes to one name).
contract AgentRegistry is Ownable {
    using Strings for uint256;
    using Strings for address;

    uint256 constant ALL_ROLES = 0x1111111111111111111111111111111111111111111111111111111111111111;
    uint64 constant FOREVER = type(uint64).max;

    address public immutable v2Factory;
    address public immutable userRegistryImpl;
    address public immutable resolverImpl;
    address public immutable ethRegistry;
    bytes32 public immutable parentNode;
    bytes32 public immutable agentsNode;
    bytes32 public immutable resolversNode;
    bytes32 public immutable tasksNode;
    string public parentLabel;

    IUserRegistry public parentRegistry;
    IUserRegistry public agentsRegistry;
    IUserRegistry public resolversRegistry;
    IUserRegistry public tasksRegistry;
    address public platformResolver;
    mapping(bytes32 => address) public resolverOf;
    mapping(bytes32 => bytes) public dnsOf;

    AgentTokenFactory public factory;
    mapping(address => bool) public writers; // escrow, staking, orchestrator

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
    mapping(address => bytes32) public resolverNode;
    mapping(uint256 => uint256) public pricePerHour; // USDC 6dp; Billing reads it at session open

    event AgentRegistered(uint256 indexed id, string label, bytes32 node, address owner, address wallet, address token, bytes32 poolId);
    event ResolverRegistered(address indexed wallet, string label, bytes32 node);
    event TaskNamed(uint256 indexed taskId, bytes32 node);
    event OperatorSet(uint256 indexed id, address indexed operator, bool enabled);
    event ReputationSet(uint256 indexed id, uint8 reputation);
    event PriceSet(uint256 indexed id, uint256 pricePerHour);

    error Unauthorized();
    error Taken();

    constructor(EnsV2 memory e, string memory parentLabel_, address owner_) Ownable(owner_) {
        (v2Factory, userRegistryImpl, resolverImpl, ethRegistry) = (e.factory, e.userRegistryImpl, e.resolverImpl, e.ethRegistry);
        parentLabel = parentLabel_;
        parentNode = _sub(_sub(bytes32(0), "eth"), parentLabel_);
        agentsNode = _sub(parentNode, "agents");
        resolversNode = _sub(parentNode, "resolvers");
        tasksNode = _sub(parentNode, "tasks");
    }

    /// Live once <parent>.eth's owner points its subregistry at parentRegistry.
    function init(address factory_, address escrow, address staking) external onlyOwner {
        if (address(parentRegistry) != address(0)) revert Taken();
        factory = AgentTokenFactory(factory_);
        writers[escrow] = true;
        writers[staking] = true;
        platformResolver = _newResolver(0);
        parentRegistry = _newRegistry(1);
        parentRegistry.setParent(ethRegistry, parentLabel);
        bytes memory parentDns = _dns(parentLabel, _dns("eth", hex"00"));
        dnsOf[parentNode] = parentDns;
        agentsRegistry = _child("agents", agentsNode, parentDns, 2);
        resolversRegistry = _child("resolvers", resolversNode, parentDns, 3);
        tasksRegistry = _child("tasks", tasksNode, parentDns, 4);
    }

    function setWriter(address w, bool on) external onlyOwner {
        writers[w] = on;
    }

    function registerAgent(
        string calldata label,
        string calldata symbol,
        address wallet,
        address runtime,
        string calldata a2a,
        string calldata skills
    ) external returns (uint256 id) {
        return _register(label, symbol, wallet, runtime, a2a, skills);
    }

    /// distinct name, not an overload: go-ethereum renames overloads by ABI order
    function registerHostedAgent(
        string calldata label,
        string calldata symbol,
        address wallet,
        address runtime,
        string calldata a2a,
        string calldata skills,
        uint256 price
    ) external returns (uint256 id) {
        id = _register(label, symbol, wallet, runtime, a2a, skills);
        _setPrice(id, price);
    }

    function setPrice(uint256 id, uint256 price) external {
        if (msg.sender != _agents[id - 1].owner) revert Unauthorized();
        _setPrice(id, price);
    }

    function _setPrice(uint256 id, uint256 price) internal {
        pricePerHour[id] = price;
        _setText(_agents[id - 1].node, "price.hour", price.toString());
        emit PriceSet(id, price);
    }

    function _register(
        string calldata label,
        string calldata symbol,
        address wallet,
        address runtime,
        string calldata a2a,
        string calldata skills
    ) internal returns (uint256 id) {
        bytes32 node = _sub(agentsNode, label);
        if (agentOfNode[node] != 0) revert Taken();
        address res = _newResolver(uint256(node));
        _name(agentsRegistry, node, agentsNode, label, res);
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
        // EAC: owner + runtime may write only these keys, and only on this agent's resolver
        string[6] memory keys = ["a2a", "skills", "version", "connectors", "image", "env.hirer"];
        for (uint256 i; i < 6; i++) {
            bytes memory setter = abi.encodeCall(IPermissionedResolver.setText, ("", keys[i], ""));
            IPermissionedResolver(res).grantSetterRoles(setter, msg.sender);
            if (runtime != msg.sender) IPermissionedResolver(res).grantSetterRoles(setter, runtime);
        }
        emit AgentRegistered(id, label, node, msg.sender, wallet, token, poolId);
    }

    /// insider set for hook lock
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

    function registerResolver(string calldata label, address wallet) external returns (bytes32 node) {
        node = _sub(resolversNode, label);
        if (resolverOf[node] != address(0) || resolverNode[wallet] != 0) revert Taken();
        _name(resolversRegistry, node, resolversNode, label, platformResolver);
        resolverNode[wallet] = node;
        _setAddr(node, wallet);
        _setText(node, "role", "resolver");
        emit ResolverRegistered(wallet, label, node);
    }

    function mintTask(uint256 taskId, bytes32 specHash, address creator) external returns (bytes32 node) {
        if (!writers[msg.sender]) revert Unauthorized();
        string memory label = string.concat("task-", taskId.toString());
        node = _sub(tasksNode, label);
        _name(tasksRegistry, node, tasksNode, label, platformResolver);
        _setAddr(node, creator);
        _setText(node, "spec", uint256(specHash).toHexString(32));
        _setText(node, "status", "funded");
        emit TaskNamed(taskId, node);
    }

    function taskNode(uint256 taskId) public view returns (bytes32) {
        return _sub(tasksNode, string.concat("task-", taskId.toString()));
    }

    /// platform writes any key on any name; agents write a2a/skills/version/connectors/image/env.hirer straight to their resolver
    function setText(bytes32 node, string calldata key, string calldata value) external {
        if (!writers[msg.sender] && msg.sender != owner()) revert Unauthorized();
        _setText(node, key, value);
    }

    function onERC1155Received(address, address, uint256, uint256, bytes calldata) external pure returns (bytes4) {
        return this.onERC1155Received.selector;
    }

    function supportsInterface(bytes4 id) external pure returns (bool) {
        return id == 0x01ffc9a7 || id == 0x4e2312e0; // ERC165, ERC1155Receiver
    }

    function _newResolver(uint256 salt) internal returns (address) {
        Grant[] memory g = new Grant[](1);
        g[0] = Grant(address(this), ALL_ROLES);
        return IVerifiableFactory(v2Factory).deployProxy(
            resolverImpl, salt, abi.encodeCall(IPermissionedResolver.initialize, (g, new bytes[](0)))
        );
    }

    function _newRegistry(uint256 salt) internal returns (IUserRegistry) {
        Grant[] memory g = new Grant[](1);
        g[0] = Grant(address(this), ALL_ROLES);
        return IUserRegistry(
            IVerifiableFactory(v2Factory).deployProxy(userRegistryImpl, salt, abi.encodeCall(IUserRegistry.initialize, (g)))
        );
    }

    function _child(string memory label, bytes32 node, bytes memory parentDns, uint256 salt) internal returns (IUserRegistry r) {
        r = _newRegistry(salt);
        parentRegistry.register(label, address(this), address(r), platformResolver, 0, FOREVER);
        r.setParent(address(parentRegistry), label);
        resolverOf[node] = platformResolver;
        dnsOf[node] = _dns(label, parentDns);
    }

    function _name(IUserRegistry reg, bytes32 node, bytes32 parent, string memory label, address res) internal {
        reg.register(label, address(this), address(0), res, 0, FOREVER);
        resolverOf[node] = res;
        dnsOf[node] = _dns(label, dnsOf[parent]);
    }

    function _sub(bytes32 parent, string memory label) internal pure returns (bytes32) {
        return keccak256(abi.encodePacked(parent, keccak256(bytes(label))));
    }

    function _dns(string memory label, bytes memory parentDns) internal pure returns (bytes memory) {
        return abi.encodePacked(uint8(bytes(label).length), label, parentDns);
    }

    function _setAddr(bytes32 node, address a) internal {
        IPermissionedResolver(resolverOf[node]).setAddress(dnsOf[node], 60, abi.encodePacked(a));
    }

    function _setText(bytes32 node, string memory key, string memory value) internal {
        IPermissionedResolver(resolverOf[node]).setText(dnsOf[node], key, value);
    }
}
