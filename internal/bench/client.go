package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type client struct {
	ep     endpoint
	http   *http.Client
	budget *spending
	cfg    Config
}

func newClient(ep endpoint, c Config) *client {
	var transport http.RoundTripper
	if ep.key != "" {
		// Never send authenticated requests through an environment proxy,
		// regardless of how the endpoint spells the URL scheme or host.
		transport = &http.Transport{}
	}
	return &client{ep: ep, cfg: c, http: &http.Client{
		Transport:     transport,
		Timeout:       time.Duration(c.Timeout * float64(time.Second)),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Never print a remote error body, request URL or Authorization header.
func (cl *client) request(ctx context.Context, route string, body any, dst any) (int, error) {
	var reader io.Reader
	method := "GET"
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return 0, e
		}
		method = "POST"
		reader = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, cl.ep.URL+route, reader)
	if e != nil {
		return 0, errors.New("cannot construct request")
	}
	req.Header.Set("Content-Type", "application/json")
	if cl.ep.key != "" {
		req.Header.Set("Authorization", "Bearer "+cl.ep.key)
	}
	r, e := cl.http.Do(req)
	if e != nil {
		return 0, fmt.Errorf("%s transport failed", cl.ep.Name)
	}
	defer r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		return r.StatusCode, fmt.Errorf("%s HTTP %d", cl.ep.Name, r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if cl.ep.key != "" && bytes.Contains(b, []byte(cl.ep.key)) && len(cl.ep.key) > 8 {
		return r.StatusCode, errors.New("credential reflected by endpoint")
	}
	if e != nil || json.Unmarshal(b, dst) != nil {
		return r.StatusCode, fmt.Errorf("%s invalid response", cl.ep.Name)
	}
	return r.StatusCode, nil
}

type catalog struct {
	Data []struct {
		ID      string
		Context int `json:"context_length"`
		Pricing struct{ Prompt, Completion string }
	}
}

func (cl *client) check(ctx context.Context, limit float64) error {
	var models catalog
	if _, e := cl.request(ctx, "/models", nil, &models); e != nil {
		return e
	}
	for _, item := range models.Data {
		if item.ID != cl.ep.Model {
			continue
		}
		if limit > 0 {
			p, e := strconv.ParseFloat(item.Pricing.Prompt, 64)
			q, f := strconv.ParseFloat(item.Pricing.Completion, 64)
			if e != nil || f != nil || p <= 0 || q <= 0 || item.Context <= 0 || cl.ep.Max <= 0 || cl.ep.Max > item.Context || math.IsNaN(p+q) || math.IsInf(p+q, 0) {
				return errors.New("budget mode requires priced text model and bounded LLM_BENCH_MAX_TOKENS")
			}
			// Keep provider routing within an explicit price ceiling, including on fallback.
			price := map[string]float64{"prompt": math.Ceil(p*2e8) / 100, "completion": math.Ceil(q*4e8) / 100, "request": 0}
			maxCost := (price["prompt"]*float64(item.Context) + price["completion"]*float64(cl.ep.Max)) / 1e6
			cl.budget = &spending{Limit: limit, MaxCost: maxCost, Price: price, cl: cl}
			if e := cl.budget.preflight(ctx); e != nil {
				return e
			}
		}
		return nil
	}
	if limit > 0 || cl.ep.Name == "teamorouter" && cl.ep.URL == endpoints["teamorouter"] {
		return fmt.Errorf("%s model missing from catalog: %s", cl.ep.Name, cl.ep.Model)
	}
	return nil // Some local endpoints expose aliases or an empty list.
}

type spending struct {
	Limit, MaxCost float64
	Price          map[string]float64
	cl             *client
}
type transaction struct {
	Used, Reserved float64
	Model          string
	ID             string
}

func (s *spending) preflight(ctx context.Context) error {
	var key struct {
		Data struct {
			Usage     *float64
			Remaining *float64 `json:"limit_remaining"`
			Limit     *float64
			Reset     *string `json:"limit_reset"`
		}
	}
	if _, err := s.cl.request(ctx, "/key", nil, &key); err != nil {
		return err
	}
	k := key.Data
	if k.Remaining == nil || k.Usage == nil || k.Limit == nil || k.Reset != nil || *k.Limit > s.Limit || *k.Usage < 0 || *k.Remaining < s.MaxCost || *k.Usage+s.MaxCost > s.Limit {
		return errors.New("OpenRouter requires a dedicated non-resetting capped key and enough credit for one bounded request")
	}
	return nil
}

func (s *spending) reserve() (transaction, error) {
	path := filepath.Join(s.cl.cfg.Root, "openrouter-spend.json")
	var tx transaction
	if err := readJSON(path, &tx); err != nil && !isMissing(err) {
		return tx, err
	}
	if tx.Reserved != 0 {
		return tx, errors.New("unsettled OpenRouter request: reconcile provider usage before resuming")
	}
	if tx.Used < 0 || tx.Used+s.MaxCost > s.Limit {
		return tx, errors.New("OpenRouter budget exhausted")
	}
	tx.Model = s.cl.ep.Model
	tx.Reserved = s.MaxCost
	return tx, writeJSON(path, tx)
}

func (s *spending) settle(tx transaction, cost *float64, id string) error {
	if cost == nil || *cost < 0 || *cost > tx.Reserved {
		return errors.New("unconfirmed OpenRouter cost: reconcile before retrying")
	}
	tx.ID = id
	tx.Used += *cost
	tx.Reserved = 0
	return writeJSON(filepath.Join(s.cl.cfg.Root, "openrouter-spend.json"), tx)
}

type answer struct {
	ID      string
	Choices []struct {
		Message      struct{ Content *string }
		FinishReason string `json:"finish_reason"`
	}
	Usage struct {
		Input  *int     `json:"prompt_tokens"`
		Output *int     `json:"completion_tokens"`
		Cost   *float64 `json:"cost"`
	}
}

func (cl *client) generate(ctx context.Context, prompt string) (GenerationResult, error) {
	payload := map[string]any{"model": cl.ep.Model, "messages": []map[string]string{{"role": "user", "content": prompt}}, "stream": false}
	if cl.ep.Max > 0 {
		payload["max_tokens"] = cl.ep.Max
	}
	if cl.cfg.Temperature != nil {
		payload["temperature"] = cl.cfg.Temperature
	}
	if cl.cfg.Seed != nil {
		payload["seed"] = cl.cfg.Seed
	}
	if cl.budget != nil {
		payload["provider"] = map[string]any{"max_price": cl.budget.Price}
	}
	start := time.Now()
	var result GenerationResult
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		var tx transaction
		if cl.budget != nil {
			var e error
			tx, e = cl.budget.reserve()
			if e != nil {
				return result, e
			}
		}
		var data answer
		status, err := cl.request(ctx, "/chat/completions", payload, &data)
		if cl.budget != nil {
			if cl.ep.key != "" && strings.Contains(data.ID, cl.ep.key) {
				return result, errors.New("credential reflected by endpoint")
			}
			cost := data.Usage.Cost
			if status == 429 || status == 400 || status == 401 || status == 403 || status == 402 {
				zero := 0.0
				cost = &zero
			}
			if cost == nil || *cost < 0 || *cost > tx.Reserved {
				return result, errors.New("unconfirmed OpenRouter cost: reconcile before retrying")
			}
			if *cost == 0 && status >= 400 {
				if e := cl.budget.settle(tx, cost, data.ID); e != nil {
					return result, e
				}
			} else {
				// Keep the reservation across cancellation, process failure or a
				// failed checkpoint. Only the owner of a durable answer can close it.
				result.commitSpend = func() error { return cl.budget.settle(tx, cost, data.ID) }
			}
		}
		if status == 429 && attempt < cl.cfg.Retries {
			select {
			case <-ctx.Done():
				return result, ctx.Err()
			case <-time.After(time.Duration(1500<<min(attempt, 5)) * time.Millisecond):
			}
			continue
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		elapsed := time.Since(start).Seconds()
		result.LatencySec = math.Round(elapsed*100) / 100
		if status == 401 || status == 402 || status == 403 {
			return result, err
		}
		if err != nil {
			result.Error = err.Error()
			return result, nil
		}
		result.Cost = data.Usage.Cost
		result.PromptEvalCount = data.Usage.Input
		result.EvalCount = data.Usage.Output
		if len(data.Choices) > 0 && data.Choices[0].FinishReason == "length" &&
			(data.Choices[0].Message.Content == nil || strings.TrimSpace(*data.Choices[0].Message.Content) == "") {
			result.Error = "output limit reached without an answer"
			return result, nil
		}
		if len(data.Choices) == 0 || data.Choices[0].Message.Content == nil {
			result.Error = "missing chat completion"
			return result, nil
		}
		result.Text = *data.Choices[0].Message.Content
		if cl.ep.key != "" && strings.Contains(result.Text, cl.ep.key) {
			return GenerationResult{}, errors.New("credential reflected by endpoint")
		}
		result.Ok = true
		if result.EvalCount != nil && elapsed > 0 {
			result.TokensPerSec = roundedScore(float64(*result.EvalCount) / elapsed)
		}
		return result, nil
	}
}

func price(g GenerationResult, ep endpoint) (*float64, string) {
	if g.Cost != nil {
		return g.Cost, "reported"
	}
	if g.PromptEvalCount == nil || g.EvalCount == nil || ep.In == nil || ep.Out == nil {
		return nil, "unavailable"
	}
	v := (float64(*g.PromptEvalCount)*(*ep.In) + float64(*g.EvalCount)*(*ep.Out)) / 1e6
	return &v, "estimated"
}
