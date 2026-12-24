// Package claude is the adapter of Anthropic's Claude models, through the official Go SDK.
package claude

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/anthropics/anthropic-sdk-go/packages/param"

	"github.com/altnovatrail/tutor/provider"
	"github.com/altnovatrail/tutor/provider/claude/catalog"
)

// Model is a Claude model the adapter can call: package catalog's, which holds the models, their
// efforts and those at which thinking can be turned off without the SDK. The adapter reads
// them there, so that there is one list of them.
type Model = catalog.Model

// Client calls one Claude model.
type Client struct {
	sdk   anthropic.Client
	model Model
}

// Dial is the adapter as the library takes it (provider.Dial): the client of the model of the
// catalog with the ID, with the key.
func Dial(id, key string) (provider.Model, error) {
	i := slices.IndexFunc(catalog.Models, func(m Model) bool { return m.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("claude: the adapter calls no model %s", id)
	}
	return New(key, catalog.Models[i]), nil
}

// New returns a client of the model with the given API key. The client takes nothing from the
// process's environment: not the SDK's defaults — the address, a key, a token, a profile, the
// federation, headers — and not its OpenTelemetry tracing, which by default writes spans into the
// process's TracerProvider, sends their trace context to Anthropic and, by a variable, puts the
// requests and the answers in them. The call goes to the production address, with the key and the
// adapter's client, provider.HTTPClient. The options are for tests: a fake server's URL.
func New(apiKey string, m Model, opts ...option.RequestOption) *Client {
	opts = append([]option.RequestOption{
		option.WithoutEnvironmentDefaults(),
		option.WithoutOpenTelemetry(),
		option.WithHTTPClient(provider.HTTPClient()),
		option.WithAPIKey(apiKey),
	}, opts...)
	return &Client{sdk: anthropic.NewClient(opts...), model: m}
}

// Name is how the board shows the model.
func (c *Client) Name() string { return c.model.Name }

// Prices are what the model's tokens cost, by the catalog.
func (c *Client) Prices() provider.Prices { return PricesOf(c.model) }

// PricesOf are the prices of a model of the catalog, its long ones too where it has them.
func PricesOf(m Model) provider.Prices {
	p := prices(m)
	if m.Long != nil {
		long := prices(*m.Long)
		p.LongAbove, p.Long = m.LongAbove, &long
	}
	return p
}

func prices(m Model) provider.Prices {
	return provider.Prices{Input: m.Input, Output: m.Output, CacheRead: m.CacheRead,
		CacheWrite: map[time.Duration]float64{catalog.TTL5m: m.Write5m, catalog.TTL1h: m.Write1h}, Read: catalog.PricesRead}
}

// Ask sends the pictures and the text and asks for JSON that follows the schema, or for a call of
// one of its tools, at the request's effort, and streams the answer, so that it sees when the
// answer's first text, or the first of a tool's input, comes. Every model
// in Models thinks adaptively when the request names no thinking, and on all but Haiku 5.5
// thinking cannot be turned off, so the effort is what sets how much a model reasons. Without one,
// a model takes its own default: medium on Haiku 5.5, Sonnet 5.6 and Opus 5.6, high on Fable 5.2
// (Anthropic's guides Models overview and Effort). A request without thinking names its effort,
// since thinking turns off only at some levels. A picture is never shrunk: a picture larger than
// the model takes fails the call, rather than leave the model's pixels off the picture's. A photo
// of a page comes already at the size Fit gives (provider.Photo).
func (c *Client) Ask(ctx context.Context, r provider.Request) (provider.Response, error) {
	if err := c.check(r); err != nil {
		return provider.Response{}, err
	}
	// The SDK sends a request again after some failures; each attempt passes through here, and the
	// time of the first text is counted from the attempt that answered.
	attempts := 0
	var sent time.Time
	count := option.WithMiddleware(func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
		attempts++
		sent = time.Now()
		return next(req)
	})
	// A refusal for a limit or of the key is not sent again (provider.NoRetry).
	var refused provider.Refusal
	stream := c.sdk.Messages.NewStreaming(ctx, c.params(r), count, option.WithMiddleware(provider.NoRetry(Refusal, &refused)))
	defer func() { _ = stream.Close() }()
	var (
		msg     anthropic.Message
		first   time.Duration
		began   bool // message_start came, with the input tokens
		counted bool // message_delta came, with the final count of the output tokens
		err     error
	)
	for err == nil && stream.Next() {
		event := stream.Current()
		err = msg.Accumulate(event)
		switch {
		case event.Type == "message_start":
			began = true
		case event.Type == "message_delta":
			counted = true
		case first == 0 && event.Type == "content_block_delta" && (event.Delta.Type == "text_delta" || event.Delta.Type == "input_json_delta"):
			first = time.Since(sent)
		}
	}
	if err == nil {
		err = stream.Err()
	}
	// Tokens are billed whatever the answer, so they go back with an error too. Anthropic counts
	// the input without the cache: the writes and the read come beside it.
	u := msg.Usage
	resp := provider.Response{
		Model:           msg.Model,
		InputTokens:     u.InputTokens,
		CacheWrites:     cacheWrites(u),
		CacheReadTokens: u.CacheReadInputTokens,
		OutputTokens:    u.OutputTokens,
		ThinkingTokens:  u.OutputTokensDetails.ThinkingTokens,
		FirstToken:      first,
		Retries:         max(attempts-1, 0),
		Partial:         began && !counted,
	}
	switch {
	case err != nil:
		return resp, refused.Of(err)
	case !counted:
		return resp, errors.New("claude: the answer stopped before it was finished")
	}
	switch msg.StopReason {
	case anthropic.StopReasonRefusal:
		return resp, fmt.Errorf("%w: the model refused (%s)", provider.ErrNoAnswer, msg.StopDetails.Category)
	case anthropic.StopReasonMaxTokens:
		return resp, fmt.Errorf("%w: the answer ran out of tokens", provider.ErrNoAnswer)
	case stopSchema:
		return resp, fmt.Errorf("%w: the answer never matched the schema", provider.ErrNoAnswer)
	}
	if len(r.Tools) > 0 {
		return toolAnswer(r, msg, resp)
	}
	var text strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	if text.Len() == 0 {
		return resp, fmt.Errorf("%w: the answer has no text", provider.ErrNoAnswer)
	}
	resp.JSON = text.String()
	return resp, nil
}

// stopSchema is the stop reason of an answer that never matched the schema of its request, which
// Anthropic's SDK has no constant for yet: the text is no answer to read.
const stopSchema anthropic.StopReason = "schema_enforcement_failed"

// toolAnswer is the answer of a request with tools: the input of the one tool the model called,
// which must be one the request offered. An answer that called none, as one that wrote text
// alone, is no answer: the request asked the model to act by its tools.
func toolAnswer(r provider.Request, msg anthropic.Message, resp provider.Response) (provider.Response, error) {
	for _, block := range msg.Content {
		if block.Type != "tool_use" {
			continue
		}
		if !slices.ContainsFunc(r.Tools, func(t provider.Tool) bool { return t.Name == block.Name }) {
			return resp, fmt.Errorf("%w: the model called the tool %q, which the request did not offer", provider.ErrNoAnswer, block.Name)
		}
		resp.JSON, resp.Tool = string(block.Input), block.Name
		return resp, nil
	}
	return resp, fmt.Errorf("%w: the model called no tool", provider.ErrNoAnswer)
}

// The limits of a picture that a model of the high-resolution tier takes unshrunk, every model of
// the catalog among them: its long edge, rounded up to a whole patch, and its patches of 28 px, by
// Anthropic's guide Vision.
const (
	patchSide = 28
	maxEdge   = 2576
	maxPatch  = 4784
)

// Fit is the size at which a photo of width × height px comes to the model unshrunk, by Anthropic's
// rule (provider.Fitter): with oversized_image set to error, a larger one would fail the call.
func (c *Client) Fit(width, height int) (int, int) {
	return provider.FitPatches(width, height, patchSide, maxEdge, maxPatch)
}

// MaxImages is the most pictures the adapter sends in one request. Above 20, a stricter limit of
// size holds for every picture of the request (Anthropic's guide Vision), and with oversized_image
// set to error a picture over it would fail the call. A request of the measurement holds three at
// most.
const MaxImages = 20

// check refuses, before any call, what the adapter will not send: pictures provider.CheckImages
// refuses, an effort level the model does not know, or an answer without thinking at a level where
// its thinking does not turn off.
func (c *Client) check(r provider.Request) error {
	if err := provider.CheckImages(r, MaxImages); err != nil {
		return fmt.Errorf("claude: %w", err)
	}
	if err := provider.CheckTools(r); err != nil {
		return fmt.Errorf("claude: %w", err)
	}
	if r.Effort != "" && !slices.Contains(catalog.Efforts, r.Effort) {
		return fmt.Errorf("claude: no effort level %q", r.Effort)
	}
	if r.NoThinking && (c.model.ThinkingOff == "" || !slices.Contains(catalog.ThinkingOffEfforts, r.Effort)) {
		return fmt.Errorf("claude: %s cannot answer without thinking at the effort %q", c.model.Name, r.Effort)
	}
	return nil
}

// params is the request as the API takes it: one message of the pictures in their order, each a
// block of its own after a block of its label, as Anthropic advises for several pictures ("Image
// 1:", "Image 2:"), and the text after them. Instructions the request marks to cache end at a
// breakpoint of the cache, for the 5 minutes Anthropic keeps a write by default: the prefix up to
// it — the system prompt — is the same in every request of their kind, and the message after it,
// the work, is never cached. A request with tools goes with no format of its answer and lets the
// model call one tool at most, by the choice auto, which leaves its thinking on.
func (c *Client) params(r provider.Request) anthropic.MessageNewParams {
	system := anthropic.TextBlockParam{Text: r.Instructions}
	// Blank instructions are no prefix to cache, and no breakpoint goes on them.
	if r.CacheInstructions && strings.TrimSpace(r.Instructions) != "" {
		system.CacheControl = anthropic.NewCacheControlEphemeralParam()
	}
	content := make([]anthropic.ContentBlockParamUnion, 0, 2*len(r.Images)+1)
	for _, im := range r.Images {
		if im.Label != "" {
			content = append(content, anthropic.NewTextBlock(im.Label))
		}
		media, data := im.MediaType()
		image := anthropic.NewImageBlockBase64(media, base64.StdEncoding.EncodeToString(data))
		image.OfImage.Transformations.OversizedImage = anthropic.ImageTransformationsParamOversizedImageError
		content = append(content, image)
	}
	content = append(content, anthropic.NewTextBlock(r.Text))
	p := anthropic.MessageNewParams{
		Model:     c.model.ID,
		MaxTokens: r.MaxOutputTokens,
		System:    []anthropic.TextBlockParam{system},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(content...)},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffort(r.Effort),
		},
	}
	if len(r.Tools) == 0 {
		p.OutputConfig.Format = anthropic.JSONOutputFormatParam{Schema: r.Schema}
	}
	for _, t := range r.Tools {
		// The schema goes as its map is encoded, its keys sorted, so that the same tool is the same
		// bytes in every request.
		tool := anthropic.ToolUnionParamOfTool(param.Override[anthropic.ToolInputSchemaParam](t.Schema), t.Name)
		if t.Description != "" {
			tool.OfTool.Description = anthropic.String(t.Description)
		}
		p.Tools = append(p.Tools, tool)
	}
	if len(r.Tools) > 0 {
		p.ToolChoice = anthropic.ToolChoiceUnionParam{OfAuto: &anthropic.ToolChoiceAutoParam{DisableParallelToolUse: anthropic.Bool(true)}}
	}
	if r.NoThinking {
		off := anthropic.NewThinkingConfigDisabledParam()
		p.Thinking.OfDisabled = &off
	}
	return p
}

// cacheWrites are the writes to the cache of a usage, by how long the cache keeps them, none when
// there are none. A write the usage does not divide by its time counts at five minutes, the time
// Anthropic keeps a write for by default.
func cacheWrites(u anthropic.Usage) []provider.CacheWrite {
	var ws []provider.CacheWrite
	m5, h1 := u.CacheCreation.Ephemeral5mInputTokens, u.CacheCreation.Ephemeral1hInputTokens
	if rest := u.CacheCreationInputTokens - m5 - h1; rest > 0 {
		m5 += rest
	}
	if m5 > 0 {
		ws = append(ws, provider.CacheWrite{TTL: catalog.TTL5m, Tokens: m5})
	}
	if h1 > 0 {
		ws = append(ws, provider.CacheWrite{TTL: catalog.TTL1h, Tokens: h1})
	}
	return ws
}

// The messages that tell a refusal for a limit by their words. The words of a message are no
// contract: a refusal whose words change is a failure of AI until the table and its tests follow,
// and the sources are read again before each release.
const (
	ownerLimit     = "You have reached your specified API usage limits"
	workspaceLimit = "You have reached your specified workspace API usage limits"
	lowBalance     = "Your credit balance is too low to access the Anthropic API"
	// notTheKey begins a 401 that is no fault of the key: a request from a browser, which tutor never
	// sends.
	notTheKey = "CORS requests are not allowed for this Organization"
)

// Refusal reads an error response of the Messages API, answered at the time at: a spend limit the
// owner set, 400 invalid_request_error with its words; the cap of the tier, 429 with the error code
// enforced_spend_limit_reached, which lets the key go at 00:00 UTC on the first day of the next
// month; a balance spent, by its words at any status; a fault of billing, 402; and the key refused,
// 401. The owner's limit names when access returns only in the words of its message, which are no
// contract, so it returns with no time.
func Refusal(status int, body []byte, at time.Time) provider.Refusal {
	var e struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Details struct {
				ErrorCode string `json:"error_code"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	m := e.Error.Message
	switch {
	case strings.HasPrefix(m, lowBalance):
		return provider.Refusal{Limit: provider.LimitBalance}
	case status == http.StatusBadRequest && e.Error.Type == "invalid_request_error" && (strings.HasPrefix(m, ownerLimit) || strings.HasPrefix(m, workspaceLimit)):
		return provider.Refusal{Limit: provider.LimitOwner}
	case status == http.StatusTooManyRequests && e.Error.Details.ErrorCode == "enforced_spend_limit_reached":
		return provider.Refusal{Limit: provider.LimitTier, Returns: nextMonth(at)}
	case status == http.StatusPaymentRequired:
		return provider.Refusal{Limit: provider.LimitBilling}
	case status == http.StatusUnauthorized && !strings.HasPrefix(m, notTheKey):
		return provider.Refusal{Key: true}
	}
	return provider.Refusal{}
}

// nextMonth is 00:00 UTC on the first day of the month after the one at falls on, in UTC.
func nextMonth(at time.Time) time.Time {
	at = at.UTC()
	return time.Date(at.Year(), at.Month()+1, 1, 0, 0, 0, 0, time.UTC)
}

// Check checks the key by counting the tokens of one word for the model: token counting is free
// (Anthropic's guide Token counting), and the word is no learner's. A 403 is a key without rights
// to the model (provider.Checked).
func (c *Client) Check(ctx context.Context) error {
	var refused provider.Refusal
	_, err := c.sdk.Messages.CountTokens(ctx, anthropic.MessageCountTokensParams{
		Model:    c.model.ID,
		Messages: []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock("ok"))},
	}, option.WithMiddleware(provider.NoRetry(Refusal, &refused)))
	status := 0
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		status = apiErr.StatusCode
	}
	return provider.Checked(err, refused, status)
}
