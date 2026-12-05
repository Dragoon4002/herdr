// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {Strings} from "@openzeppelin/contracts/utils/Strings.sol";
import {IPoolManager} from "@uniswap/v4-core/src/interfaces/IPoolManager.sol";
import {IUnlockCallback} from "@uniswap/v4-core/src/interfaces/callback/IUnlockCallback.sol";
import {TickMath} from "@uniswap/v4-core/src/libraries/TickMath.sol";
import {PoolKey} from "@uniswap/v4-core/src/types/PoolKey.sol";
import {Currency} from "@uniswap/v4-core/src/types/Currency.sol";
import {BalanceDelta} from "@uniswap/v4-core/src/types/BalanceDelta.sol";
import {SwapParams} from "@uniswap/v4-core/src/types/PoolOperation.sol";
import {AgentRegistry} from "./AgentRegistry.sol";
import {PoolLib} from "./PoolLib.sol";

interface IStaking {
    function openDispute(uint256 taskId, uint256 nAgents) external;
}

/// Task lifecycle + settlement through AgentHook pools.
/// Funded -> Planned -> InProgress -> Delivered -> SplitProposed -> Settled | Disputed -> Resolved
contract TaskEscrow is Ownable, IUnlockCallback {
    using Strings for uint256;

    enum State {
        None,
        Funded,
        Planned,
        InProgress,
        Delivered,
        SplitProposed,
        Settled,
        Disputed,
        Resolved
    }

    // settlement split of each agent's share (bps)
    uint256 public constant AGENT_BPS = 7500;
    uint256 public constant BUYBACK_BPS = 1500; // agent token buyback -> locked POL
    uint256 public constant PLAT_BPS = 500; // PLAT buyback -> treasury
    // remainder (5% + dust) -> resolver reward pool
    uint256 public constant APPROVAL_WINDOW = 1 days;
    uint256 public constant MAX_AGENTS = 16;

    struct Task {
        address creator;
        State state;
        uint64 deadline; // approval window end
        uint32 approvals; // bit0 creator, bit i+1 agent i
        uint256 bounty;
        bytes32 spec;
        bytes32 plan;
        uint256[] agents; // stage i -> agents[i]
        bytes32[] results;
        uint8[] scores;
        uint16[] split; // bps, sums 10_000
    }

    IPoolManager public immutable poolManager;
    IERC20 public immutable usdc;
    address public immutable plat;
    address public immutable hook;
    AgentRegistry public immutable registry;
    IStaking public immutable staking;
    address public orchestrator;

    Task[] internal _tasks; // id = index + 1
    mapping(uint256 => uint256) public pending; // agentId -> unsettled tasks (hook insider lock)

    event TaskCreated(uint256 indexed id, address indexed creator, uint256 bounty, bytes32 spec, uint256[] agents);
    event PlanSet(uint256 indexed id, bytes32 plan);
    event StageSubmitted(uint256 indexed id, uint256 indexed stage, uint256 indexed agentId, bytes32 result);
    event SplitProposed(uint256 indexed id, uint8[] scores, uint16[] split, uint64 deadline);
    event Approved(uint256 indexed id, address indexed by);
    event Disputed(uint256 indexed id, address indexed by);
    event Settled(uint256 indexed id, State state, uint16[] split);
    event Payout(uint256 indexed id, uint256 indexed agentId, address wallet, uint256 usdc, uint256 buybackUsdc);

    error BadState();
    error Unauthorized();
    error BadSplit();

    constructor(
        IPoolManager pm,
        address usdc_,
        address plat_,
        address hook_,
        AgentRegistry registry_,
        IStaking staking_,
        address orchestrator_,
        address owner_
    ) Ownable(owner_) {
        poolManager = pm;
        usdc = IERC20(usdc_);
        plat = plat_;
        hook = hook_;
        registry = registry_;
        staking = staking_;
        orchestrator = orchestrator_;
    }

    function setOrchestrator(address o) external onlyOwner {
        orchestrator = o;
    }

    modifier only(address a) {
        if (msg.sender != a) revert Unauthorized();
        _;
    }

    modifier inState(uint256 id, State s) {
        if (_tasks[id - 1].state != s) revert BadState();
        _;
    }

    // ---------------- lifecycle ----------------

    function createTask(uint256 bounty, bytes32 spec, uint256[] calldata agentIds) external returns (uint256 id) {
        require(agentIds.length > 0 && agentIds.length <= MAX_AGENTS && bounty > 0, "args");
        for (uint256 i; i < agentIds.length; i++) {
            require(agentIds[i] > 0 && agentIds[i] <= registry.agentCount(), "agent");
        }
        usdc.transferFrom(msg.sender, address(this), bounty);
        Task storage t = _tasks.push();
        t.creator = msg.sender;
        t.state = State.Funded;
        t.bounty = bounty;
        t.spec = spec;
        t.agents = agentIds;
        t.results = new bytes32[](agentIds.length);
        id = _tasks.length;
        registry.mintTask(id, spec, msg.sender);
        emit TaskCreated(id, msg.sender, bounty, spec, agentIds);
    }

    function setPlan(uint256 id, bytes32 plan) external only(orchestrator) inState(id, State.Funded) {
        Task storage t = _tasks[id - 1];
        t.plan = plan;
        t.state = State.Planned;
        for (uint256 i; i < t.agents.length; i++) pending[t.agents[i]]++;
        bytes32 node = registry.taskNode(id);
        registry.setText(node, "plan", uint256(plan).toHexString(32));
        registry.setText(node, "status", "planned");
        emit PlanSet(id, plan);
    }

    /// Agent owner, runtime key or wallet submits its stage result hash.
    function submitStage(uint256 id, uint256 stage, bytes32 result) external {
        Task storage t = _tasks[id - 1];
        if (t.state != State.Planned && t.state != State.InProgress) revert BadState();
        if (!registry.isOperator(t.agents[stage], msg.sender)) revert Unauthorized();
        require(result != 0 && t.results[stage] == 0, "result");
        t.results[stage] = result;
        t.state = State.InProgress;
        emit StageSubmitted(id, stage, t.agents[stage], result);
        for (uint256 i; i < t.results.length; i++) if (t.results[i] == 0) return;
        t.state = State.Delivered;
    }

    function proposeSplit(uint256 id, uint8[] calldata scores, uint16[] calldata split)
        external
        only(orchestrator)
        inState(id, State.Delivered)
    {
        Task storage t = _tasks[id - 1];
        if (scores.length != t.agents.length) revert BadSplit();
        _checkSplit(split, t.agents.length);
        t.scores = scores;
        t.split = split;
        t.state = State.SplitProposed;
        t.deadline = uint64(block.timestamp + APPROVAL_WINDOW);
        emit SplitProposed(id, scores, split, t.deadline);
    }

    /// Creator and every agent owner approve; last approval settles.
    function approve(uint256 id) external inState(id, State.SplitProposed) {
        Task storage t = _tasks[id - 1];
        require(block.timestamp <= t.deadline, "expired");
        uint32 mask = _partyMask(t, msg.sender);
        if (mask == 0) revert Unauthorized();
        t.approvals |= mask;
        emit Approved(id, msg.sender);
        if (t.approvals == uint32((1 << (t.agents.length + 1)) - 1)) _settle(id, t.split, State.Settled);
    }

    /// Window expired with no reject = approved.
    function finalize(uint256 id) external inState(id, State.SplitProposed) {
        Task storage t = _tasks[id - 1];
        require(block.timestamp > t.deadline, "window");
        _settle(id, t.split, State.Settled);
    }

    /// Any party rejects inside window -> resolvers assigned.
    /// ponytail: no dispute deposit yet; add when griefing matters.
    function dispute(uint256 id) external inState(id, State.SplitProposed) {
        Task storage t = _tasks[id - 1];
        require(block.timestamp <= t.deadline, "expired");
        if (_partyMask(t, msg.sender) == 0) revert Unauthorized();
        t.state = State.Disputed;
        registry.setText(registry.taskNode(id), "status", "disputed");
        staking.openDispute(id, t.agents.length);
        emit Disputed(id, msg.sender);
    }

    /// Staking posts median split (empty = keep proposed).
    function resolveDispute(uint256 id, uint16[] calldata split)
        external
        only(address(staking))
        inState(id, State.Disputed)
    {
        Task storage t = _tasks[id - 1];
        if (split.length == 0) {
            _settle(id, t.split, State.Resolved);
        } else {
            _checkSplit(split, t.agents.length);
            _settle(id, split, State.Resolved);
        }
    }

    // ---------------- views ----------------

    function getTask(uint256 id) external view returns (Task memory) {
        return _tasks[id - 1];
    }

    function taskCount() external view returns (uint256) {
        return _tasks.length;
    }

    // ---------------- settlement ----------------

    function _settle(uint256 id, uint16[] memory split, State finalState) internal {
        Task storage t = _tasks[id - 1];
        t.state = finalState;
        t.split = split;
        for (uint256 i; i < t.agents.length; i++) {
            uint256 a = t.agents[i];
            pending[a]--;
            // rep = avg(old, score)
            if (t.scores.length > 0) registry.setReputation(a, uint8((uint256(registry.reputation(a)) + t.scores[i]) / 2));
        }
        poolManager.unlock(abi.encode(id));
        registry.setText(registry.taskNode(id), "status", finalState == State.Settled ? "settled" : "resolved");
        emit Settled(id, finalState, split);
    }

    function unlockCallback(bytes calldata data) external only(address(poolManager)) returns (bytes memory) {
        uint256 id = abi.decode(data, (uint256));
        Task storage t = _tasks[id - 1];
        uint256 swapIn; // USDC owed to PM
        uint256 platTotal;
        uint256 paid;
        for (uint256 i; i < t.agents.length; i++) {
            AgentRegistry.Agent memory ag = registry.agent(t.agents[i]);
            uint256 share = t.bounty * t.split[i] / 10_000;
            uint256 pay = share * AGENT_BPS / 10_000;
            uint256 buy = share * BUYBACK_BPS / 10_000;
            usdc.transfer(ag.wallet, pay);
            if (buy > 0) _buybackToPOL(id, ag.token, ag.wallet, buy);
            emit Payout(id, t.agents[i], ag.wallet, pay, buy);
            swapIn += buy;
            platTotal += share * PLAT_BPS / 10_000;
            paid += pay;
        }
        if (platTotal > 0) {
            PoolKey memory k = PoolLib.keyFor(plat, address(usdc), hook);
            uint256 out = _swapUsdcIn(id, k, platTotal);
            poolManager.take(Currency.wrap(plat), owner(), out);
            swapIn += platTotal;
        }
        PoolLib.pay(poolManager, Currency.wrap(address(usdc)), swapIn);
        usdc.transfer(address(staking), t.bounty - paid - swapIn); // reward pool + dust
        return "";
    }

    /// Swap USDC->agent token at zero fee, lock tokens as single-sided POL, dust -> agent wallet.
    function _buybackToPOL(uint256 id, address token, address wallet, uint256 usdcIn) internal {
        PoolKey memory k = PoolLib.keyFor(token, address(usdc), hook);
        uint256 out = _swapUsdcIn(id, k, usdcIn);
        bool tokenIs0 = token < address(usdc);
        BalanceDelta d = PoolLib.addSingleSided(poolManager, k, tokenIs0, out);
        uint256 used = uint256(uint128(-(tokenIs0 ? d.amount0() : d.amount1())));
        if (out > used) poolManager.take(Currency.wrap(token), wallet, out - used);
    }

    function _swapUsdcIn(uint256 id, PoolKey memory k, uint256 amountIn) internal returns (uint256 out) {
        bool usdcIs0 = Currency.unwrap(k.currency0) == address(usdc);
        BalanceDelta d = poolManager.swap(
            k,
            SwapParams(usdcIs0, -int256(amountIn), usdcIs0 ? TickMath.MIN_SQRT_PRICE + 1 : TickMath.MAX_SQRT_PRICE - 1),
            abi.encode(id)
        );
        out = uint256(uint128(usdcIs0 ? d.amount1() : d.amount0()));
    }

    // ---------------- internal ----------------

    function _partyMask(Task storage t, address who) internal view returns (uint32 mask) {
        if (who == t.creator) mask = 1;
        for (uint256 i; i < t.agents.length; i++) {
            AgentRegistry.Agent memory ag = registry.agent(t.agents[i]);
            if (who == ag.owner || who == ag.wallet) mask |= uint32(1 << (i + 1));
        }
    }

    function _checkSplit(uint16[] calldata split, uint256 n) internal pure {
        if (split.length != n) revert BadSplit();
        uint256 s;
        for (uint256 i; i < n; i++) s += split[i];
        if (s != 10_000) revert BadSplit();
    }
}
