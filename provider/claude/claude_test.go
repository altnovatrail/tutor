package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/altnovatrail/tutor/provider"
	"github.com/altnovatrail/tutor/provider/claude/catalog"
)

// The events of a streamed answer, as the API sends them: the start with the input tokens, a
// thinking block, a ping, the text of the answer in two parts, and the end with the final count
// of the output tokens and of those spent thinking.
const (
	evStart     = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-6","content":[],"stop_reason":null,"stop_sequence":null,"stop_details":null,"usage":{"input_tokens":1300,"output_tokens":1}}}`
	evThinking  = `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`
	evSignature = `{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"c2ln"}}`
	evStop0     = `{"type":"content_block_stop","index":0}`
	evText      = `{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`
	evPing      = `{"type":"ping"}`
	evDelta1    = `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"{\"verdict\":\"error\","}}`
	evDelta2    = `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"\"mark\":null}"}}`
	evStop1     = `{"type":"content_block_stop","index":1}`
	evEnd       = `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":45,"output_tokens_details":{"thinking_tokens":30}}}`
	evMsgStop   = `{"type":"message_stop"}`
	answer      = `{"verdict":"error","mark":null}`
)

// sse is a stream of the events, each named by its own type, as the SDK reads them.
func sse(events ...string) string {
	var b strings.Builder
	for _, data := range events {
		var e struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(data), &e)
		fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", e.Type, data)
	}
	return b.String()
}

var goodStream = sse(evStart, evThinking, evSignature, evStop0, evText, evPing, evDelta1, evDelta2, evStop1, evEnd, evMsgStop)

// reply is one answer of the fake API: an event stream, or, with a status, an error in JSON.
type reply struct {
	status int
	header http.Header
	body   string
}

// fake keeps the raw body of every request the fake API got.
type fake struct {
	mu     sync.Mutex
	bodies []string
}

func (f *fake) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.bodies)
}

// serve starts a fake API with the handler and returns a client of the model that calls it and
// sends a failed request again up to retries times.
func serve(t *testing.T, m Model, retries int, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New("test-key", m, option.WithBaseURL(srv.URL), option.WithMaxRetries(retries))
}

// fakeAPI answers /v1/messages with the replies in turn, and with the last one once they run out.
// The client sends a failed request again as many times as there are replies after the first.
func fakeAPI(t *testing.T, m Model, replies ...reply) (*Client, *fake) {
	t.Helper()
	f := &fake{}
	c := serve(t, m, len(replies)-1, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("X-Api-Key") != "test-key" {
			t.Errorf("request to %s with key %q", r.URL.Path, r.Header.Get("X-Api-Key"))
		}
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies = append(f.bodies, string(body))
		rep := replies[min(len(f.bodies), len(replies))-1]
		f.mu.Unlock()
		maps.Copy(w.Header(), rep.header)
		if rep.status == 0 {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
		} else {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(rep.status)
		}
		_, _ = io.WriteString(w, rep.body)
	})
	return c, f
}

var request = provider.Request{
	Instructions: "Read and judge.",
	Text:         "Task: 3x + 1 = 7",
	Images:       []provider.Image{{PNG: []byte("png")}},
	SchemaName:   "verdict",
	Schema:       map[string]any{"type": "object"},
	Effort:       "high",
}

func holds(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("the request does not hold %s:\n%s", want, body)
		}
	}
}

func TestAsk(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[2], reply{body: goodStream})
	resp, err := c.Ask(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if resp.JSON != answer || resp.Model != "claude-opus-5-6" || resp.InputTokens != 1300 || resp.OutputTokens != 45 ||
		resp.ThinkingTokens != 30 || resp.Retries != 0 || resp.Partial || resp.FirstToken <= 0 {
		t.Errorf("response = %+v", resp)
	}
	sent := f.requests()[0]
	holds(t, sent, `"model":"claude-opus-5-6"`, `"stream":true`, `"type":"image"`, `"media_type":"image/png"`,
		`"transformations":{"oversized_image":"error"}`, `"effort":"high"`, `"type":"json_schema"`, `"system":[{"text":"Read and judge."`)
	if strings.Contains(sent, `"thinking"`) {
		t.Errorf("a request with its thinking on sent a thinking setting:\n%s", sent)
	}
	if c.Name() != "Claude Opus 5.6" {
		t.Errorf("name = %q", c.Name())
	}
	if p := c.Prices(); p.Input != 4 || p.Output != 20 || p.CacheRead != 0.20 || p.CacheWrite[catalog.TTL5m] != 5 || p.CacheWrite[catalog.TTL1h] != 8 || p.Long != nil || p.Read != catalog.PricesRead {
		t.Errorf("prices = %+v", p)
	}
	if len(resp.CacheWrites) != 0 || resp.CacheReadTokens != 0 {
		t.Errorf("a call without the cache has cache tokens: %+v", resp)
	}
}

// The tokens of the cache come beside the input, which Anthropic counts without them: the writes by
// how long the cache keeps them, a write not divided by its time at five minutes, and the read.
func TestCacheTokens(t *testing.T) {
	start := strings.Replace(evStart, `"usage":{"input_tokens":1300,"output_tokens":1}`,
		`"usage":{"input_tokens":1300,"output_tokens":1,"cache_creation_input_tokens":260,"cache_read_input_tokens":500,"cache_creation":{"ephemeral_5m_input_tokens":150,"ephemeral_1h_input_tokens":100}}`, 1)
	c, _ := fakeAPI(t, catalog.Models[2], reply{body: sse(start, evThinking, evSignature, evStop0, evText, evPing, evDelta1, evDelta2, evStop1, evEnd, evMsgStop)})
	resp, err := c.Ask(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	want := []provider.CacheWrite{{TTL: catalog.TTL5m, Tokens: 160}, {TTL: catalog.TTL1h, Tokens: 100}}
	if resp.InputTokens != 1300 || resp.CacheReadTokens != 500 || !slices.Equal(resp.CacheWrites, want) {
		t.Errorf("tokens = input %d, read %d, writes %+v", resp.InputTokens, resp.CacheReadTokens, resp.CacheWrites)
	}
	// 1300 × $4 + 160 × $5 + 100 × $8 + 500 × $0.20 + 45 × $20, a million each.
	if usd, ok := c.Prices().Cost(resp); !ok || math.Abs(usd-0.0078) > 1e-12 {
		t.Errorf("cost = %v, %v", usd, ok)
	}
}

// Instructions marked to cache end at a breakpoint of the cache, for five minutes, and nothing
// after them is marked: the message of the work is never cached. The two answers, recorded as the
// API gives them, are a write of the prefix and a read of it, and their tokens and price come back
// as such.
func TestCacheInstructions(t *testing.T) {
	usage := func(write, read int) string {
		return strings.Replace(evStart, `"usage":{"input_tokens":1300,"output_tokens":1}`,
			fmt.Sprintf(`"usage":{"input_tokens":994,"output_tokens":1,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":0}}`, write, read, write), 1)
	}
	stream := func(start string) reply {
		return reply{body: sse(start, evThinking, evSignature, evStop0, evText, evPing, evDelta1, evDelta2, evStop1, evEnd, evMsgStop)}
	}
	c, f := fakeAPI(t, catalog.Models[2], stream(usage(1362, 0)), stream(usage(0, 1362)))
	r := request
	r.CacheInstructions = true
	wrote, err := c.Ask(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	read, err := c.Ask(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	for _, sent := range f.requests() {
		holds(t, sent, `"system":[{"text":"Read and judge.","cache_control":{"type":"ephemeral"},"type":"text"}]`)
		if n := strings.Count(sent, `"cache_control"`); n != 1 || strings.Contains(sent, `"ttl"`) {
			t.Errorf("the request has %d breakpoints of the cache, or a lifetime of its own:\n%s", n, sent)
		}
	}
	if !slices.Equal(wrote.CacheWrites, []provider.CacheWrite{{TTL: catalog.TTL5m, Tokens: 1362}}) || wrote.CacheReadTokens != 0 ||
		len(read.CacheWrites) != 0 || read.CacheReadTokens != 1362 || wrote.InputTokens != 994 || read.InputTokens != 994 {
		t.Errorf("the write is %+v, the read %+v", wrote, read)
	}
	// 994 × $4 + 1362 × $5 or × $0.20 + 45 × $20, a million each.
	w, _ := c.Prices().Cost(wrote)
	h, _ := c.Prices().Cost(read)
	if math.Abs(w-0.011686) > 1e-12 || math.Abs(h-0.0051484) > 1e-12 {
		t.Errorf("costs = %v and %v", w, h)
	}
}

// A request that marks no instructions to cache has no breakpoint of the cache, nor one that marks
// blank instructions.
func TestNoCache(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[2], reply{body: goodStream})
	blank := request
	blank.Instructions, blank.CacheInstructions = " ", true
	for _, r := range []provider.Request{request, blank} {
		if _, err := c.Ask(context.Background(), r); err != nil {
			t.Fatal(err)
		}
	}
	for _, sent := range f.requests() {
		if strings.Contains(sent, "cache_control") {
			t.Errorf("a request without instructions to cache has a breakpoint:\n%s", sent)
		}
	}
}

// Haiku 5.5 prices a prompt over 100 000 tokens, the cache counted in, higher.
func TestLongPrices(t *testing.T) {
	p := PricesOf(catalog.Models[0])
	if p.LongAbove != 100000 || p.Long == nil || p.Long.Input != 0.50 || p.Long.Output != 2.50 || p.Long.CacheRead != 0.05 || p.Long.CacheWrite[catalog.TTL1h] != 1 {
		t.Fatalf("Haiku's prices = %+v, long %+v", p, p.Long)
	}
	short, _ := p.Cost(provider.Response{InputTokens: 90000, OutputTokens: 1000})
	long, _ := p.Cost(provider.Response{InputTokens: 90000, CacheReadTokens: 20000, OutputTokens: 1000})
	if math.Abs(short-0.0095) > 1e-12 || math.Abs(long-0.0485) > 1e-12 {
		t.Errorf("costs = %v and %v", short, long)
	}
	for _, m := range catalog.Models[1:] {
		if p := PricesOf(m); p.LongAbove != 0 || p.Long != nil || p.CacheRead == 0 || p.CacheWrite[catalog.TTL5m] == 0 {
			t.Errorf("%s: prices = %+v", m.ID, p)
		}
	}
}

// A value of the schema written as JSON goes out as it is written, in its own order.
func TestSchemaOrder(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[2], reply{body: goodStream})
	r := request
	r.Schema = map[string]any{"type": "object", "properties": json.RawMessage(`{"verdict": {}, "mark": {}}`)}
	if _, err := c.Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	holds(t, f.requests()[0], `"properties":{"verdict":{},"mark":{}}`)
}

// The model and the effort a request names are the ones that reach the API, and a request without
// an effort leaves the model its own default.
func TestModelAndEffort(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[0], reply{body: goodStream})
	r := request
	r.Effort = "low"
	if _, err := c.Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	holds(t, f.requests()[0], `"model":"claude-haiku-5-5"`, `"effort":"low"`)
	r.Effort = ""
	if _, err := c.Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if sent := f.requests()[1]; strings.Contains(sent, `"effort"`) {
		t.Errorf("a request without an effort sent one:\n%s", sent)
	}
}

// Haiku 5.5 turns its thinking off with "disabled", and alone does.
func TestNoThinking(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[0], reply{body: goodStream})
	r := request
	r.Effort, r.NoThinking = "low", true
	if _, err := c.Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	holds(t, f.requests()[0], `"thinking":{"type":"disabled"}`, `"effort":"low"`)
}

// What a model cannot do is refused before any call: an unknown effort, and an answer without
// thinking on a model whose thinking does not turn off, at xhigh or max, or with no effort named.
func TestRefusedBeforeCall(t *testing.T) {
	tests := []struct {
		name       string
		model      Model
		effort     string
		noThinking bool
		want       string
	}{
		{"an unknown effort", catalog.Models[2], "extreme", false, `no effort level "extreme"`},
		{"Opus without thinking", catalog.Models[2], "low", true, "cannot answer without thinking"},
		{"Fable without thinking", catalog.Models[3], "low", true, "cannot answer without thinking"},
		{"Haiku without thinking at xhigh", catalog.Models[0], "xhigh", true, `at the effort "xhigh"`},
		{"Haiku without thinking at max", catalog.Models[0], "max", true, `at the effort "max"`},
		{"Sonnet without thinking", catalog.Models[1], "low", true, "cannot answer without thinking"},
		{"Haiku without thinking and no effort", catalog.Models[0], "", true, `at the effort ""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, f := fakeAPI(t, tt.model, reply{body: goodStream})
			r := request
			r.Effort, r.NoThinking = tt.effort, tt.noThinking
			if _, err := c.Ask(context.Background(), r); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to hold %q", err, tt.want)
			}
			if n := len(f.requests()); n != 0 {
				t.Errorf("the API was called %d times", n)
			}
		})
	}
}

// The first token is when the answer's text begins, not when the stream does.
func TestFirstToken(t *testing.T) {
	head := sse(evStart, evThinking, evSignature, evStop0, evText)
	text := sse(evDelta1, evDelta2)
	tail := sse(evStop1, evEnd, evMsgStop)
	c := serve(t, catalog.Models[2], 0, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		for _, part := range []struct {
			body  string
			pause time.Duration
		}{{head, 50 * time.Millisecond}, {text, 150 * time.Millisecond}, {tail, 0}} {
			_, _ = io.WriteString(w, part.body)
			flusher.Flush()
			time.Sleep(part.pause)
		}
	})
	start := time.Now()
	resp, err := c.Ask(context.Background(), request)
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if resp.FirstToken < 50*time.Millisecond || resp.FirstToken > took-100*time.Millisecond {
		t.Errorf("first token at %v of %v, want it after the thinking and well before the end", resp.FirstToken, took)
	}
}

// A request the SDK sends again after a failure counts as a retry.
func TestRetry(t *testing.T) {
	overloaded := reply{status: 529, header: http.Header{"Retry-After-Ms": {"0"}}, body: `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`}
	c, f := fakeAPI(t, catalog.Models[2], overloaded, reply{body: goodStream})
	resp, err := c.Ask(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Retries != 1 || len(f.requests()) != 2 || resp.JSON != answer {
		t.Errorf("response = %+v after %d requests, want one retry", resp, len(f.requests()))
	}
}

// A call that fails before the stream begins has no tokens; one that breaks off after it began is
// partial, with the tokens counted so far.
func TestFailures(t *testing.T) {
	t.Run("a refused request", func(t *testing.T) {
		c, f := fakeAPI(t, catalog.Models[2], reply{status: 400, body: `{"type":"error","error":{"type":"invalid_request_error","message":"bad"}}`})
		resp, err := c.Ask(context.Background(), request)
		var apiErr *anthropic.Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 || resp.InputTokens != 0 || resp.Partial || len(f.requests()) != 1 {
			t.Errorf("= %+v, %v, want a 400 without tokens, asked once", resp, err)
		}
	})
	broken := map[string]string{
		"an error in the stream":  sse(evStart, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`),
		"a stream that just ends": sse(evStart, evText, evDelta1),
	}
	for name, body := range broken {
		t.Run(name, func(t *testing.T) {
			c, _ := fakeAPI(t, catalog.Models[2], reply{body: body})
			resp, err := c.Ask(context.Background(), request)
			if err == nil || !resp.Partial || resp.InputTokens != 1300 {
				t.Errorf("= %+v, %v, want a partial answer with its input tokens", resp, err)
			}
		})
	}
	t.Run("a stream the clock cuts off", func(t *testing.T) {
		c := serve(t, catalog.Models[2], 0, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, sse(evStart))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		})
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		resp, err := c.Ask(ctx, request)
		if !errors.Is(err, context.DeadlineExceeded) || !resp.Partial || resp.InputTokens != 1300 {
			t.Errorf("= %+v, %v, want a partial answer cut off by the clock", resp, err)
		}
	})
}

// Every model of the list has its own ID, name and price, and its thinking turns off at high and
// below with the setting Anthropic names for it, or not at all.
func TestModels(t *testing.T) {
	ids, names := map[string]bool{}, map[string]bool{}
	for _, m := range catalog.Models {
		if m.ID == "" || m.Name == "" || m.Input <= 0 || m.Output <= m.Input || ids[m.ID] || names[m.Name] {
			t.Errorf("model %+v", m)
		}
		ids[m.ID], names[m.Name] = true, true
		want := []string{"low", "medium", "high"}
		switch m.ThinkingOff {
		case "":
			want = nil
		case "disabled":
		default:
			t.Errorf("%s turns its thinking off with %q, which the adapter does not send", m.Name, m.ThinkingOff)
		}
		if got := m.NoThinkingEfforts(); !slices.Equal(got, want) {
			t.Errorf("%s answers without thinking at %v, want %v", m.Name, got, want)
		}
	}
}

func TestNoAnswer(t *testing.T) {
	tests := map[string]string{
		"a refusal": sse(evStart, `{"type":"message_delta","delta":{"stop_reason":"refusal","stop_sequence":null,"stop_details":{"type":"refusal","category":"cyber","explanation":"x"}},"usage":{"output_tokens":3}}`, evMsgStop),
		"out of tokens": sse(evStart, evThinking, evStop0, evText, evDelta1, evStop1,
			`{"type":"message_delta","delta":{"stop_reason":"max_tokens","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":16000,"output_tokens_details":{"thinking_tokens":15990}}}`, evMsgStop),
		"off the schema": sse(evStart, evThinking, evStop0, evText, evDelta1, evStop1,
			`{"type":"message_delta","delta":{"stop_reason":"schema_enforcement_failed","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":9}}`, evMsgStop),
		"no text": sse(evStart, `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":2}}`, evMsgStop),
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			c, _ := fakeAPI(t, catalog.Models[2], reply{body: body})
			resp, err := c.Ask(context.Background(), request)
			if !errors.Is(err, provider.ErrNoAnswer) || resp.Partial || resp.InputTokens != 1300 || resp.OutputTokens == 0 {
				t.Errorf("= %+v, %v, want ErrNoAnswer with the billed tokens", resp, err)
			}
		})
	}
}

// The pictures go in their order in one message, each a block of its own after a block of its
// label, and the text after them.
func TestImages(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[2], reply{body: goodStream})
	r := request
	r.Images = []provider.Image{{Label: "Image 1: the sheet as it was finished.", PNG: []byte("one")},
		{Label: "Image 2: the sheet before erasure 1.", PNG: []byte("two")}, {Label: "Image 3: the sheet before erasure 2.", PNG: []byte("three")}}
	if _, err := c.Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Messages []struct {
			Content []struct {
				Type   string `json:"type"`
				Text   string `json:"text"`
				Source struct {
					Data string `json:"data"`
				} `json:"source"`
				Transformations struct {
					OversizedImage string `json:"oversized_image"`
				} `json:"transformations"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(f.requests()[0]), &sent); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range sent.Messages[0].Content {
		switch b.Type {
		case "text":
			got = append(got, "text "+b.Text)
		case "image":
			got = append(got, "image "+b.Source.Data+" "+b.Transformations.OversizedImage)
		}
	}
	want := []string{
		"text Image 1: the sheet as it was finished.", "image b25l error",
		"text Image 2: the sheet before erasure 1.", "image dHdv error",
		"text Image 3: the sheet before erasure 2.", "image dGhyZWU= error",
		"text Task: 3x + 1 = 7",
	}
	if len(sent.Messages) != 1 || !slices.Equal(got, want) {
		t.Errorf("the message = %q, want %q", got, want)
	}
}

// Pictures the adapter will not send are refused before any call: none, an empty one, several
// without their labels, more than MaxImages.
func TestImagesRefused(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[2], reply{body: goodStream})
	many := make([]provider.Image, MaxImages+1)
	for i := range many {
		many[i] = provider.Image{Label: fmt.Sprintf("Image %d:", i+1), PNG: []byte("png")}
	}
	for _, tt := range []struct {
		images []provider.Image
		want   string
	}{
		{nil, "a request without a picture"},
		{[]provider.Image{{PNG: nil}}, "picture 1 has no PNG and no JPEG"},
		{[]provider.Image{{Label: "Image 1:", PNG: []byte("a")}, {PNG: []byte("b")}}, "picture 2 of 2 has no label"},
		{many, "a request of 21 pictures, and the adapter sends 20 at most"},
	} {
		r := request
		r.Images = tt.images
		if _, err := c.Ask(context.Background(), r); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%d pictures: %v, want %q", len(tt.images), err, tt.want)
		}
	}
	if n := len(f.requests()); n != 0 {
		t.Errorf("refused requests reached the API %d times", n)
	}
	// One picture without a label goes as it is, as the board sends it.
	if _, err := c.Ask(context.Background(), request); err != nil {
		t.Error(err)
	}
	// A text alone, as the assessment of a text an earlier call read, goes without a picture.
	textOnly := request
	textOnly.Images, textOnly.NoPicture = nil, true
	if _, err := c.Ask(context.Background(), textOnly); err != nil {
		t.Error(err)
	}
	// Marked a text alone, it is refused with a picture or a blank text, and reaches no API.
	for _, bad := range []provider.Request{{Text: "x", Images: request.Images, NoPicture: true}, {Text: " \n", NoPicture: true}} {
		if _, err := c.Ask(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "a request of a text alone") {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if bodies := f.requests(); len(bodies) != 2 || strings.Contains(bodies[1], `"image"`) || !strings.Contains(bodies[1], request.Text) {
		t.Errorf("the request of a text alone is %v", bodies[len(bodies)-1:])
	}
}

// The adapter as the library takes it makes the client of every model of the catalog, and of no other.
func TestDial(t *testing.T) {
	for _, m := range catalog.Models {
		if c, err := Dial(m.ID, "k"); err != nil || c == nil || c.Name() != m.Name {
			t.Errorf("%s: %v, %v", m.ID, c, err)
		}
	}
	if _, err := Dial("claude-9", "k"); err == nil {
		t.Error("an unknown model dials")
	}
}

// Each refusal of a limit or of the key is its own error, sent once: the SDK sends it again with a
// reply after it, so a second request would end in the good stream. A plain 429 and a 401 that is
// no fault of the key are failures, and the 429 is sent again.
func TestRefusals(t *testing.T) {
	errorOf := func(status int, typ, message, code string) reply {
		details := ""
		if code != "" {
			details = `,"details":{"error_code":"` + code + `"}`
		}
		return reply{status: status, header: http.Header{"Retry-After-Ms": {"0"}, "Date": {"Mon, 30 Nov 2026 23:59:59 GMT"}}, body: `{"type":"error","error":{"type":"` + typ + `","message":"` + message + `"` + details + `}}`}
	}
	december := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for name, tt := range map[string]struct {
		reply   reply
		limit   provider.Limit
		returns time.Time
		key     bool
	}{
		"a spend limit of the organization":            {errorOf(400, "invalid_request_error", "You have reached your specified API usage limits. You will regain access on 2026-12-01 at 00:00 UTC.", ""), provider.LimitOwner, time.Time{}, false},
		"a spend limit of a workspace":                 {errorOf(400, "invalid_request_error", "You have reached your specified workspace API usage limits. You will regain access on 2026-12-01 at 00:00 UTC.", ""), provider.LimitOwner, time.Time{}, false},
		"the cap of the tier":                          {errorOf(429, "rate_limit_error", "You have reached your API usage limits: your organization has crossed its monthly API usage threshold.", "enforced_spend_limit_reached"), provider.LimitTier, december, false},
		"a balance spent":                              {errorOf(400, "invalid_request_error", "Your credit balance is too low to access the Anthropic API. Please go to Plans & Billing to upgrade or purchase credits.", ""), provider.LimitBalance, time.Time{}, false},
		"a balance spent, at a status the SDK retries": {errorOf(500, "api_error", "Your credit balance is too low to access the Anthropic API.", ""), provider.LimitBalance, time.Time{}, false},
		"billing":     {errorOf(402, "billing_error", "There is an issue with your billing.", ""), provider.LimitBilling, time.Time{}, false},
		"a wrong key": {errorOf(401, "authentication_error", "invalid x-api-key", ""), "", time.Time{}, true},
	} {
		t.Run(name, func(t *testing.T) {
			c, f := fakeAPI(t, catalog.Models[2], tt.reply, reply{body: goodStream})
			_, err := c.Ask(context.Background(), request)
			var le *provider.LimitError
			gotLimit, gotReturns := provider.Limit(""), time.Time{}
			if errors.As(err, &le) {
				gotLimit, gotReturns = le.Limit, le.Returns
			}
			if gotLimit != tt.limit || !gotReturns.Equal(tt.returns) || errors.Is(err, provider.ErrKeyRefused) != tt.key {
				t.Errorf("error = %v; want the limit %q returning %v, the key refused %v", err, tt.limit, tt.returns, tt.key)
			}
			if n := len(f.requests()); n != 1 {
				t.Errorf("the refusal was sent %d times", n)
			}
		})
	}
	for name, first := range map[string]reply{
		"a plain 429":          errorOf(429, "rate_limit_error", "Number of request tokens has exceeded your per-minute rate limit", ""),
		"a 401 from a browser": errorOf(401, "authentication_error", "CORS requests are not allowed for this Organization because of its settings.", ""),
	} {
		t.Run(name, func(t *testing.T) {
			c, f := fakeAPI(t, catalog.Models[2], first, first)
			_, err := c.Ask(context.Background(), request)
			var le *provider.LimitError
			if err == nil || errors.As(err, &le) || errors.Is(err, provider.ErrKeyRefused) {
				t.Errorf("error = %v; want a plain failure", err)
			}
			if want := map[int]int{429: 2, 401: 1}[first.status]; len(f.requests()) != want {
				t.Errorf("sent %d times, want %d", len(f.requests()), want)
			}
		})
	}
}

// The cap of the tier lets the key go at 00:00 UTC on the first day of the next month, by the UTC
// day of the time the refusal was read at: December's runs to January, and a time already in
// December in another zone but still in November in UTC runs to December.
func TestTierReturns(t *testing.T) {
	body := []byte(`{"type":"error","error":{"type":"rate_limit_error","message":"monthly","details":{"error_code":"enforced_spend_limit_reached"}}}`)
	east := time.FixedZone("UTC+3", 3*60*60)
	for _, tt := range []struct{ at, want time.Time }{
		{time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 1, 2, 0, 0, 0, east), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
	} {
		if got := Refusal(http.StatusTooManyRequests, body, tt.at); got.Limit != provider.LimitTier || !got.Returns.Equal(tt.want) || got.Returns.Location() != time.UTC {
			t.Errorf("at %v: %+v, want access back at %v", tt.at, got, tt.want)
		}
	}
}

// The check counts the tokens of one word for the model, with no learner's content: a right key is
// taken, a wrong one refused once, one without rights to the model is told apart, and a provider
// that fails, or a model it no longer has, says nothing of the key. No error holds the key.
func TestCheck(t *testing.T) {
	const key = "the key of the owner in a test"
	for name, tt := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"taken":         {200, `{"input_tokens":8}`, nil},
		"wrong":         {401, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, provider.ErrKeyRefused},
		"no rights":     {403, `{"type":"error","error":{"type":"permission_error","message":"Your API key does not have permission to use the specified resource."}}`, provider.ErrNoRights},
		"no such model": {404, `{"type":"error","error":{"type":"not_found_error","message":"model: claude-opus-5-6"}}`, nil},
		"down":          {500, `{"type":"error","error":{"type":"api_error","message":"Internal server error"}}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var paths, bodies []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				paths, bodies = append(paths, r.URL.Path), append(bodies, string(b))
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After-Ms", "0")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)
			c := New(key, catalog.Models[2], option.WithBaseURL(srv.URL), option.WithMaxRetries(1))
			err := c.Check(context.Background())
			switch {
			case tt.status == 200 && err != nil, tt.want != nil && !errors.Is(err, tt.want), (tt.status == 500 || tt.status == 404) && (err == nil || errors.Is(err, provider.ErrKeyRefused) || errors.Is(err, provider.ErrNoRights)):
				t.Errorf("check = %v", err)
			}
			if err != nil && strings.Contains(err.Error(), key) {
				t.Errorf("the error holds the key: %v", err)
			}
			if paths[0] != "/v1/messages/count_tokens" || !strings.Contains(bodies[0], `"model":"claude-opus-5-6"`) || !strings.Contains(bodies[0], `"text":"ok"`) {
				t.Errorf("the check asked %s with %s", paths[0], bodies[0])
			}
			if want := map[int]int{401: 1, 500: 2}[tt.status]; want > 0 && len(paths) != want {
				t.Errorf("the check was sent %d times, want %d", len(paths), want)
			}
		})
	}
}

// A photo goes as a JPEG, marked to fail rather than be shrunk, and Fit gives the size of the
// high-resolution tier, at which no model of the catalog shrinks it.
func TestPhoto(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[2], reply{body: goodStream})
	r := request
	r.Images = []provider.Image{{Label: "Image 1: the photo of the page.", JPEG: []byte("photo")}}
	if _, err := c.Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	holds(t, f.requests()[0], `"media_type":"image/jpeg"`, `"transformations":{"oversized_image":"error"}`)
	var fitter provider.Fitter = c
	if w, h := fitter.Fit(3024, 4032); (w+27)/28*((h+27)/28) > 4784 || (h+27)/28*28 > 2576 {
		t.Errorf("a phone's photo fits to %d × %d, over the tier", w, h)
	}
	if w, h := fitter.Fit(1000, 1400); w != 1000 || h != 1400 {
		t.Errorf("a photo within the tier fits to %d × %d", w, h)
	}
}

// The events of an answer that calls the tool draw: its input in two parts, and the end on the
// tool's use.
const (
	evTool       = `{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"draw","input":{}}}`
	evToolDelta1 = `{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"say\": \"Done\","}}`
	evToolDelta2 = `{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":" \"marks\": []}"}}`
	evToolEnd    = `{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":45,"output_tokens_details":{"thinking_tokens":30}}}`
)

var toolRequest = provider.Request{
	Instructions: "Act on the sheet.",
	Text:         "Cross it out.",
	Images:       []provider.Image{{PNG: []byte("png")}},
	Tools: []provider.Tool{{Name: "draw", Description: "Put marks on the sheet.",
		Schema: map[string]any{"type": "object", "additionalProperties": false, "properties": json.RawMessage(`{"say": {"type": "string"}, "marks": {}}`)}}},
	ToolChoice: provider.ToolAuto,
	Effort:     "medium",
}

// A request with tools offers them with the choice auto and one call at most, asks no format of
// the answer, and its answer is the input of the tool the model called, its first part timed.
func TestTools(t *testing.T) {
	c, f := fakeAPI(t, catalog.Models[0], reply{body: sse(evStart, evThinking, evSignature, evStop0, evTool, evToolDelta1, evToolDelta2, evStop1, evToolEnd, evMsgStop)})
	resp, err := c.Ask(context.Background(), toolRequest)
	if err != nil {
		t.Fatal(err)
	}
	if resp.JSON != `{"say": "Done", "marks": []}` || resp.Tool != "draw" || resp.OutputTokens != 45 || resp.FirstToken <= 0 {
		t.Errorf("response = %+v", resp)
	}
	sent := f.requests()[0]
	holds(t, sent, `"tools":[{"input_schema":{"additionalProperties":false,"properties":{"say":{"type":"string"},"marks":{}},"type":"object"},"name":"draw","description":"Put marks on the sheet."}]`,
		`"tool_choice":{"disable_parallel_tool_use":true,"type":"auto"}`, `"effort":"medium"`)
	if strings.Contains(sent, `"format"`) || strings.Contains(sent, `"thinking"`) {
		t.Errorf("a request with tools asked a format or set its thinking:\n%s", sent)
	}
	// An empty choice is auto.
	r := toolRequest
	r.ToolChoice = ""
	if _, err := c.Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	holds(t, f.requests()[1], `"tool_choice":{"disable_parallel_tool_use":true,"type":"auto"}`)
}

// An answer to a request with tools that calls none, or calls a tool the request did not offer, is
// no answer, with its tokens billed; one that ran out of tokens or was refused stays one too.
func TestToolsNoAnswer(t *testing.T) {
	for name, body := range map[string]string{
		"text alone":    goodStream,
		"another tool":  sse(evStart, evThinking, evStop0, strings.Replace(evTool, `"draw"`, `"erase"`, 1), evToolDelta1, evToolDelta2, evStop1, evToolEnd, evMsgStop),
		"out of tokens": sse(evStart, evThinking, evStop0, evTool, evToolDelta1, evStop1, `{"type":"message_delta","delta":{"stop_reason":"max_tokens","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":64000}}`, evMsgStop),
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := fakeAPI(t, catalog.Models[0], reply{body: body})
			resp, err := c.Ask(context.Background(), toolRequest)
			if !errors.Is(err, provider.ErrNoAnswer) || resp.JSON != "" || resp.InputTokens != 1300 || resp.OutputTokens == 0 {
				t.Errorf("= %+v, %v, want ErrNoAnswer with the billed tokens", resp, err)
			}
		})
	}
}

// Tools the adapter will not send are refused before any call: with a schema of the answer too, a
// forced choice, a choice with no tools, a tool with no name, one offered twice and one with no
// schema of an object.
func TestToolsRefused(t *testing.T) {
	tool := toolRequest.Tools[0]
	for name, change := range map[string]func(*provider.Request){
		"a schema too":  func(r *provider.Request) { r.Schema = map[string]any{"type": "object"} },
		"a forced call": func(r *provider.Request) { r.ToolChoice = "any" },
		"no tools":      func(r *provider.Request) { r.Tools = nil },
		"no name":       func(r *provider.Request) { r.Tools = []provider.Tool{{Schema: tool.Schema}} },
		"twice":         func(r *provider.Request) { r.Tools = []provider.Tool{tool, tool} },
		"no schema":     func(r *provider.Request) { r.Tools = []provider.Tool{{Name: "draw"}} },
		"not an object": func(r *provider.Request) {
			r.Tools = []provider.Tool{{Name: "draw", Schema: map[string]any{"type": "array"}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, f := fakeAPI(t, catalog.Models[0], reply{body: goodStream})
			r := toolRequest
			change(&r)
			if _, err := c.Ask(context.Background(), r); err == nil {
				t.Error("no refusal")
			}
			if n := len(f.requests()); n != 0 {
				t.Errorf("the API was called %d times", n)
			}
		})
	}
}
