package rules

import (
	"context"
	"encoding/json"
	"math/bits"
	"time"
)

type EngineKey struct {
	Name    string
	Version string // adapter semantics, independent of the dependency version
}

type Definition struct {
	SchemaVersion int    `json:"schemaVersion"`
	Scene         string `json:"scene"`
	Engine        string `json:"engine"`
	EngineVersion string `json:"engineVersion"`
	Rules         Node   `json:"rules"`
	Action        Action `json:"action"`
}

type Node struct {
	Condition string          `json:"condition,omitempty"`
	Rules     []Node          `json:"rules,omitempty"`
	ID        string          `json:"id,omitempty"`
	Fn        string          `json:"fn,omitempty"`
	Args      []string        `json:"args,omitempty"`
	Operator  string          `json:"operator,omitempty"`
	Value     json.RawMessage `json:"value,omitempty"` // decode by field type, never via float64
}
type Action struct {
	Type       string   `json:"type"`
	AccountNo  string   `json:"accountNo,omitempty"`
	AccountNos []string `json:"accountNos,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

type Optional[T any] struct {
	Value T
	Known bool
}

func Text(value string) Optional[string] { return Optional[string]{Value: value, Known: value != ""} }

type Order struct {
	Country       Optional[string]
	Device        Optional[string]
	PaymentMethod Optional[string]
	Currency      Optional[string]
	AmountMinor   Optional[int64]
}
type Candidate struct {
	Channel              string
	Number               string
	DaySuccess, DayOrder Optional[int64]
}

// InputCtx is constructed by the caller. An absent key means Unknown.
type InputCtx map[string]InputValue

func (c InputCtx) String(key, value string) {
	if value != "" {
		c[key] = input(value)
	} else {
		delete(c, key)
	}
}
func (c InputCtx) Int(key string, value int64) { c[key] = input(value) }
func (c InputCtx) OptionalInt(key string, value Optional[int64]) {
	if value.Known {
		c.Int(key, value.Value)
	} else {
		delete(c, key)
	}
}

type Functions struct{}

func (Functions) RatioBPS(success, total Optional[int64]) Optional[int64] {
	if !success.Known || !total.Known || success.Value < 0 || total.Value <= 0 || success.Value > total.Value {
		return Optional[int64]{}
	}
	hi, lo := bits.Mul64(uint64(success.Value), 10000)
	q, _ := bits.Div64(hi, lo, uint64(total.Value))
	return Optional[int64]{Value: int64(q), Known: true}
}

// Status distinguishes unavailable information from a definitive negative result.
type Status string

const (
	Hit     Status = "hit"
	Miss    Status = "miss"
	Unknown Status = "unknown"
	Failed  Status = "failed"
)

type Result struct {
	RuleNo        string   `json:"ruleNo"`
	Scene         string   `json:"scene"`
	Engine        string   `json:"engine"`
	EngineVersion string   `json:"engineVersion"`
	SchemaVersion int      `json:"schemaVersion"`
	Status        Status   `json:"status"`
	Candidate     string   `json:"candidate,omitempty"`
	Action        *Action  `json:"action,omitempty"`
	Missing       []string `json:"missing,omitempty"`
	ErrorCode     string   `json:"errorCode,omitempty"`
	DurationNS    int64    `json:"durationNs"`
}
type Decision struct {
	Scores    map[string]float64 `json:"scores,omitempty"`
	ErrorCode string             `json:"errorCode,omitempty"`
	Status    Status             `json:"status"`
	Action    *Action            `json:"action,omitempty"`
	Accounts  []string           `json:"accounts,omitempty"`
	Results   []Result           `json:"results"`
}
type RouteRequest struct {
	Merchant, App string
	Order         Order
	At            time.Time
	Candidates    []Candidate
	Dispatch      bool // Choose an account for an actual request. Display-only queries keep score order.
	Preview       bool // redirect before final payment details are known
}
type Router interface {
	Decide(context.Context, RouteRequest) (Decision, error)
}
