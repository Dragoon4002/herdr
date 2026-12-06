package fundlive

import (
	"context"
	"math/big"
	"strconv"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/hedera"
	"github.com/snehendu098/herdr/internal/money"
)

type tradePlan struct {
	vault      common.Address
	in, out    fund.Token
	amountIn   *big.Int
	decisionID string
}

func (d *Desk) Execute(ctx context.Context, order ledger.Order, slippageBps int64, pxOut string) error {
	plan, err := d.plan(ctx, order)
	if err != nil {
		return err
	}
	if err := d.syncPrices(ctx, plan.in.Symbol, plan.out.Symbol); err != nil {
		return err
	}
	in, out := common.HexToAddress(plan.in.Address), common.HexToAddress(plan.out.Address)
	quoted, err := d.Chain.Quote(ctx, in, out, plan.amountIn)
	if err != nil {
		return err
	}
	res, err := d.Chain.Trade(ctx, plan.vault, in, out, plan.amountIn, trade.MinOut(quoted, slippageBps), fund.DecisionID(plan.decisionID))
	if err != nil {
		return err
	}
	if err := d.recordTrade(ctx, order, plan, res, pxOut); err != nil {
		return &hedera.UncertainError{TxHash: res.TxHash, Err: err}
	}
	d.announceTrade(plan, res)
	return nil
}

func (d *Desk) plan(ctx context.Context, order ledger.Order) (tradePlan, error) {
	vault, err := d.ActiveVault(ctx)
	if err != nil {
		return tradePlan{}, err
	}
	in, err := d.token(order.AssetIn)
	if err != nil {
		return tradePlan{}, err
	}
	out, err := d.token(order.AssetOut)
	if err != nil {
		return tradePlan{}, err
	}
	return tradePlan{vault: vault, in: in, out: out, amountIn: TokenUnits(order, in), decisionID: DecisionKey(order)}, nil
}

// Proposals carry their own decimals; the vault speaks the token's.
func TokenUnits(order ledger.Order, token fund.Token) *big.Int {
	return fund.Rescale(order.Action().AmountIn().Units(), uint8(order.Decimals), token.Decimals)
}

// Orders without a committee decision still need a stable on-chain id.
func DecisionKey(order ledger.Order) string {
	if order.DecisionID != nil {
		return strconv.FormatInt(*order.DecisionID, 10)
	}
	return "order-" + strconv.FormatInt(order.ID, 10)
}

func (d *Desk) recordTrade(ctx context.Context, order ledger.Order, plan tradePlan, res fund.TradeResult, pxOut string) error {
	url := d.Network.TxURL(res.TxHash)
	fill := ledger.Fill{QtyOut: money.FromUnits(res.AmountOut, plan.out.Decimals), Price: pxOut, TxID: res.TxHash, TxURL: url}
	lin := policy.SourceLineage(order.Source)
	ev := lin.Apply(draft(FundTrade, map[string]any{
		"vault": plan.vault.Hex(), "order_id": order.ID, "decision_id": plan.decisionID,
		"asset_in": plan.in.Symbol, "asset_out": plan.out.Symbol, "amount_in": plan.amountIn.String(),
		"amount_out": res.AmountOut.String(), "tx_hash": res.TxHash, "tx_url": url}))
	// The trade already landed on-chain: a cancelled request must not drop its record.
	ctx = context.WithoutCancel(ctx)
	return pgx.BeginFunc(ctx, d.DB, func(tx pgx.Tx) error {
		if err := ledger.ApplyFill(ctx, tx, order, fill, lin); err != nil {
			return err
		}
		return publish(ctx, tx, ev)
	})
}

func (d *Desk) announceTrade(plan tradePlan, res fund.TradeResult) {
	msg := map[string]any{"t": "trade", "v": 1, "fund": plan.vault.Hex(), "id": plan.decisionID,
		"in": plan.in.Symbol, "out": plan.out.Symbol,
		"amountIn":  money.FromUnits(plan.amountIn, plan.in.Decimals).String(),
		"amountOut": money.FromUnits(res.AmountOut, plan.out.Decimals).String(),
		"tx":        res.TxHash, "ts": d.Now().Unix()}
	d.announce(plan.vault, msg)
}
