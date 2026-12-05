// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";

interface IEscrowResolve {
    function resolveDispute(uint256 id, uint16[] calldata split) external;
}

/// Resolvers stake 100 PLAT; 3 assigned per dispute; median split executes;
/// non-responders slashed, slash + USDC reward pool share -> responders.
contract ResolverStaking is Ownable {
    uint256 public constant STAKE = 100 ether;
    uint256 public constant RESOLVERS = 3;
    uint256 public constant RULING_WINDOW = 1 days;
    uint256 public constant SLASH_BPS = 5000; // of stake
    uint256 public constant REWARD_BPS = 1000; // of USDC reward pool per dispute

    IERC20 public immutable plat;
    IERC20 public immutable usdc;
    address public escrow;

    mapping(address => uint256) public stakeOf;
    mapping(address => uint256) public busy; // open assignments
    address[] public stakers; // active (stake >= STAKE)
    mapping(address => uint256) internal _idx; // 1-based in stakers

    struct Dispute {
        uint64 deadline;
        bool done;
        uint8 nAgents;
        address[] resolvers;
    }

    mapping(uint256 => Dispute) internal _disputes;
    mapping(uint256 => mapping(address => uint16[])) internal _rulings;

    event Staked(address indexed resolver, uint256 amount);
    event Unstaked(address indexed resolver, uint256 amount);
    event DisputeOpened(uint256 indexed taskId, address[] resolvers, uint64 deadline);
    event RulingSubmitted(uint256 indexed taskId, address indexed resolver, uint16[] split);
    event Slashed(uint256 indexed taskId, address indexed resolver, uint256 amount);
    event Rewarded(uint256 indexed taskId, address indexed resolver, uint256 plat, uint256 usdc);
    event DisputeResolved(uint256 indexed taskId, uint16[] split);

    error Unauthorized();

    constructor(address plat_, address usdc_, address owner_) Ownable(owner_) {
        plat = IERC20(plat_);
        usdc = IERC20(usdc_);
    }

    function setEscrow(address e) external onlyOwner {
        require(escrow == address(0), "set");
        escrow = e;
    }

    /// Stake or top up after a slash back to STAKE.
    function stake() external {
        uint256 need = STAKE - stakeOf[msg.sender];
        require(need > 0, "staked");
        plat.transferFrom(msg.sender, address(this), need);
        stakeOf[msg.sender] = STAKE;
        if (_idx[msg.sender] == 0) {
            stakers.push(msg.sender);
            _idx[msg.sender] = stakers.length;
        }
        emit Staked(msg.sender, need);
    }

    /// ponytail: no timelock here; Bloxchain resolver wallet holds unstake behind its own timelock.
    function unstake() external {
        require(busy[msg.sender] == 0, "busy");
        uint256 amt = stakeOf[msg.sender];
        stakeOf[msg.sender] = 0;
        _remove(msg.sender);
        plat.transfer(msg.sender, amt);
        emit Unstaked(msg.sender, amt);
    }

    function stakerCount() external view returns (uint256) {
        return stakers.length;
    }

    function getDispute(uint256 taskId) external view returns (Dispute memory) {
        return _disputes[taskId];
    }

    function rulingOf(uint256 taskId, address r) external view returns (uint16[] memory) {
        return _rulings[taskId][r];
    }

    /// ponytail: prevrandao pick, consecutive from random start; VRF if stakes get real.
    function openDispute(uint256 taskId, uint256 nAgents) external {
        if (msg.sender != escrow) revert Unauthorized();
        uint256 n = stakers.length;
        require(n >= RESOLVERS, "resolvers");
        Dispute storage d = _disputes[taskId];
        uint256 start = uint256(keccak256(abi.encode(block.prevrandao, taskId))) % n;
        for (uint256 k; k < RESOLVERS; k++) {
            address r = stakers[(start + k) % n];
            d.resolvers.push(r);
            busy[r]++;
        }
        d.deadline = uint64(block.timestamp + RULING_WINDOW);
        d.nAgents = uint8(nAgents);
        emit DisputeOpened(taskId, d.resolvers, d.deadline);
    }

    function submitRuling(uint256 taskId, uint16[] calldata split) external {
        Dispute storage d = _disputes[taskId];
        require(!d.done && block.timestamp <= d.deadline, "closed");
        require(_assigned(d, msg.sender), "not assigned");
        require(_rulings[taskId][msg.sender].length == 0, "ruled");
        require(split.length == d.nAgents, "len");
        uint256 s;
        for (uint256 i; i < split.length; i++) s += split[i];
        require(s == 10_000, "sum");
        _rulings[taskId][msg.sender] = split;
        emit RulingSubmitted(taskId, msg.sender, split);
    }

    /// Anyone, once all ruled or deadline passed.
    function resolve(uint256 taskId) external {
        Dispute storage d = _disputes[taskId];
        require(d.resolvers.length > 0 && !d.done, "state");
        address[] memory responders = new address[](RESOLVERS);
        uint256 k;
        for (uint256 i; i < RESOLVERS; i++) {
            if (_rulings[taskId][d.resolvers[i]].length > 0) responders[k++] = d.resolvers[i];
        }
        require(k == RESOLVERS || block.timestamp > d.deadline, "pending");
        d.done = true;

        uint256 slashed;
        for (uint256 i; i < RESOLVERS; i++) {
            address r = d.resolvers[i];
            busy[r]--;
            if (_rulings[taskId][r].length > 0) continue;
            uint256 cut = stakeOf[r] * SLASH_BPS / 10_000;
            stakeOf[r] -= cut;
            slashed += cut;
            if (stakeOf[r] < STAKE) _remove(r);
            emit Slashed(taskId, r, cut);
        }

        uint16[] memory split;
        if (k > 0) {
            split = _median(taskId, responders, k, d.nAgents);
            uint256 usdcEach = usdc.balanceOf(address(this)) * REWARD_BPS / 10_000 / k;
            for (uint256 i; i < k; i++) {
                plat.transfer(responders[i], slashed / k);
                usdc.transfer(responders[i], usdcEach);
                emit Rewarded(taskId, responders[i], slashed / k, usdcEach);
            }
        } // else slashed PLAT stays here, proposed split executes
        emit DisputeResolved(taskId, split);
        IEscrowResolve(escrow).resolveDispute(taskId, split);
    }

    /// Per-agent median of responder vectors, renormalized to 10_000.
    function _median(uint256 taskId, address[] memory rs, uint256 k, uint256 n)
        internal
        view
        returns (uint16[] memory out)
    {
        out = new uint16[](n);
        uint256 sum;
        for (uint256 j; j < n; j++) {
            uint256[] memory v = new uint256[](k);
            for (uint256 i; i < k; i++) v[i] = _rulings[taskId][rs[i]][j];
            // k <= 3: tiny sort
            for (uint256 a; a < k; a++) {
                for (uint256 b = a + 1; b < k; b++) if (v[b] < v[a]) (v[a], v[b]) = (v[b], v[a]);
            }
            uint256 m = k % 2 == 1 ? v[k / 2] : (v[k / 2 - 1] + v[k / 2]) / 2;
            out[j] = uint16(m);
            sum += m;
        }
        if (sum == 0) return new uint16[](0);
        uint256 acc;
        for (uint256 j; j < n; j++) {
            out[j] = uint16(uint256(out[j]) * 10_000 / sum);
            acc += out[j];
        }
        out[n - 1] += uint16(10_000 - acc);
    }

    function _assigned(Dispute storage d, address r) internal view returns (bool) {
        for (uint256 i; i < d.resolvers.length; i++) if (d.resolvers[i] == r) return true;
        return false;
    }

    function _remove(address r) internal {
        uint256 i = _idx[r];
        if (i == 0) return;
        address last = stakers[stakers.length - 1];
        stakers[i - 1] = last;
        _idx[last] = i;
        stakers.pop();
        _idx[r] = 0;
    }
}
