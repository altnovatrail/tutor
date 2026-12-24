// Package catalog is the Claude models the adapter of package provider/claude calls, and their
// prices and efforts, without Anthropic's SDK: the library and the eval runner name and price a
// model by it, so that whatever takes them takes the SDK only with the adapter itself.
package catalog

import (
	"slices"
	"time"
)

// Model is a Claude model the adapter can call: its exact ID, how the board shows it,
// its price per million input and output tokens, in US dollars, those of a read from the cache and
// of a write to it for five minutes and for an hour, the prices of a prompt over LongAbove tokens
// where it has them, and the kind of thinking that turns its thinking off, or nothing if its
// thinking cannot be turned off.
type Model struct {
	ID               string
	Name             string
	Input, Output    float64
	CacheRead        float64
	Write5m, Write1h float64
	LongAbove        int64
	Long             *Model
	ThinkingOff      string
}

// PricesRead is the day the prices of Models were read on Anthropic's Pricing page.
const PricesRead = "2026-12-24"

// The times the cache keeps a write for, each at its own price.
const (
	TTL5m = 5 * time.Minute
	TTL1h = time.Hour
)

// Models are the current Claude models, cheapest first, with the IDs of Anthropic's Models overview
// and the prices of its Pricing page, read on PricesRead. Haiku 5.5 alone prices a prompt over 100
// 000 tokens higher, the cache counted in; the others take their whole context at one price. Haiku
// 5.5 alone turns its thinking off, with "disabled"; on Sonnet 5.6, Opus 5.6 and Fable 5.2 thinking
// cannot be turned off (Anthropic's guide Thinking).
var Models = []Model{
	{ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5", Input: 0.10, Output: 0.50, CacheRead: 0.01, Write5m: 0.125, Write1h: 0.20, ThinkingOff: "disabled",
		LongAbove: 100000, Long: &Model{Input: 0.50, Output: 2.50, CacheRead: 0.05, Write5m: 0.625, Write1h: 1}},
	{ID: "claude-sonnet-5-6", Name: "Claude Sonnet 5.6", Input: 2, Output: 10, CacheRead: 0.10, Write5m: 2.50, Write1h: 4},
	{ID: "claude-opus-5-6", Name: "Claude Opus 5.6", Input: 4, Output: 20, CacheRead: 0.20, Write5m: 5, Write1h: 8},
	{ID: "claude-fable-5-2", Name: "Claude Fable 5.2", Input: 8, Output: 40, CacheRead: 0.20, Write5m: 10, Write1h: 16},
}

// Efforts are the effort levels, least first. Each model in Models takes all five (Anthropic's
// guide Effort).
var Efforts = []string{"low", "medium", "high", "xhigh", "max"}

// ThinkingOffEfforts are the levels at which thinking can be turned off: high and below. At xhigh
// and max, a request that turns it off fails (Anthropic's guide Thinking).
var ThinkingOffEfforts = []string{"low", "medium", "high"}

// NoThinkingEfforts are the levels at which the model can be asked to answer without thinking:
// none if its thinking cannot be turned off.
func (m Model) NoThinkingEfforts() []string {
	if m.ThinkingOff == "" {
		return nil
	}
	return slices.Clone(ThinkingOffEfforts)
}
