package events

const (
	MonitorFired          = "monitor.fired"
	StrategySignal        = "strategy.signal"
	ScheduleTick          = "schedule.tick"
	OrderFilled           = "order.filled"
	OrderFailed           = "order.failed"
	OrderStale            = "order.stale"
	PositionChanged       = "position.changed"
	RiskBreach            = "risk.breach"
	ApprovalPending       = "approval.pending"
	ApprovalTimeout       = "approval.timeout"
	ModeChanged           = "mode.changed"
	LimitsChanged         = "limits.changed"
	DataStale             = "data.stale"
	DataDivergence        = "data.divergence"
	SodaxPairStatusChange = "sodax.pair_status_changed"
	ForecastUnavailable   = "forecast.unavailable"
	LLMUnavailable        = "llm.unavailable"
	LLMBudgetExhausted    = "llm.budget_exhausted"
	AgentCall             = "agent.call"
	CommitteeProgress     = "committee.progress"
)

const (
	Info     = "info"
	Warn     = "warn"
	Critical = "critical"
)
