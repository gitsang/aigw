package modelsdev

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gitsang/aigw/internal/store"
)

var ErrFetch = errors.New("models.dev")

const (
	ScoreProviderID   = 0
	ScoreAPIHost      = 1
	ScoreProviderName = 2
	ScoreModelID      = 3
)

const (
	defaultURL       = "https://models.dev/api.json"
	fetchTimeout     = 30 * time.Second
	maxResponseBytes = 32 << 20
	maxMatches       = 10
)

type Match struct {
	ProviderID      string          `json:"provider_id"`
	ProviderName    string          `json:"provider_name"`
	ModelID         string          `json:"model_id"`
	ModelName       string          `json:"model_name"`
	Cost            store.ModelCost `json:"cost"`
	ContextWindow   int             `json:"context_window"`
	MaxOutputTokens int             `json:"max_output_tokens"`
	Score           int             `json:"score"`
}

type Lookup struct {
	ModelID   string    `json:"model_id"`
	FetchedAt time.Time `json:"fetched_at"`
	Matches   []Match   `json:"matches"`
}

type Client struct {
	url        string
	ttl        time.Duration
	httpClient *http.Client

	mu        sync.RWMutex
	catalog   *catalog
	fetchedAt time.Time

	fetchMu sync.Mutex
}

func NewClient(url string, ttl time.Duration) *Client {
	url = strings.TrimSpace(url)
	if url == "" {
		url = defaultURL
	}
	return &Client{
		url:        url,
		ttl:        ttl,
		httpClient: &http.Client{Timeout: fetchTimeout},
	}
}

func (c *Client) LookupProvider(ctx context.Context, identity Identity, modelID string) (Lookup, error) {
	normalized := normalizeModelID(modelID)
	cat, fetchedAt, err := c.snapshot(ctx)
	if err != nil {
		return Lookup{ModelID: normalized, Matches: []Match{}}, err
	}
	return Lookup{
		ModelID:   normalized,
		FetchedAt: fetchedAt,
		Matches:   cat.matches(identity, normalized),
	}, nil
}

func (c *Client) FetchedAt() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.fetchedAt
}

func (c *Client) Matches(ctx context.Context, modelID string) ([]Match, time.Time, error) {
	normalized := normalizeModelID(modelID)
	cat, fetchedAt, err := c.snapshot(ctx)
	if err != nil {
		return []Match{}, time.Time{}, err
	}
	return cat.allMatches(normalized), fetchedAt, nil
}

func (c *Client) snapshot(ctx context.Context) (*catalog, time.Time, error) {
	c.mu.RLock()
	cat, fetchedAt := c.catalog, c.fetchedAt
	c.mu.RUnlock()
	if cat != nil && time.Since(fetchedAt) < c.ttl {
		return cat, fetchedAt, nil
	}

	c.fetchMu.Lock()
	defer c.fetchMu.Unlock()

	c.mu.RLock()
	cat, fetchedAt = c.catalog, c.fetchedAt
	c.mu.RUnlock()
	if cat != nil && time.Since(fetchedAt) < c.ttl {
		return cat, fetchedAt, nil
	}

	cat, err := c.fetch(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	fetchedAt = time.Now()
	c.mu.Lock()
	c.catalog = cat
	c.fetchedAt = fetchedAt
	c.mu.Unlock()
	return cat, fetchedAt, nil
}

func (c *Client) fetch(ctx context.Context) (*catalog, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %w", ErrFetch, err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: request failed: %w", ErrFetch, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %w", ErrFetch, err)
	}
	if len(raw) > maxResponseBytes {
		return nil, fmt.Errorf("%w: response exceeds %d bytes", ErrFetch, maxResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: unexpected status %d: %s", ErrFetch, resp.StatusCode, snippet(raw))
	}

	var payload map[string]apiProvider
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("%w: decode catalog: %w", ErrFetch, err)
	}
	return buildCatalog(payload), nil
}

func snippet(raw []byte) string {
	const max = 200
	s := strings.TrimSpace(string(raw))
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = s[:max] + "..."
	}
	return s
}

func normalizeModelID(id string) string {
	s := strings.ToLower(strings.TrimSpace(id))
	s = strings.TrimPrefix(s, "models/")
	s = strings.TrimRight(s, "/")
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.TrimSpace(s)
}

type Identity struct {
	Slug    string
	Name    string
	BaseURL string
}

func normalizeHost(baseURL string) string {
	raw := strings.TrimSpace(baseURL)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	host = strings.TrimPrefix(host, "www.")
	return host
}

type catalog struct {
	byModel map[string][]catalogModel
}

type catalogModel struct {
	providerID      string
	providerName    string
	apiHost         string
	modelID         string
	modelName       string
	cost            store.ModelCost
	contextWindow   int
	maxOutputTokens int
}

func (cat *catalog) matches(identity Identity, modelID string) []Match {
	slug := strings.TrimSpace(identity.Slug)
	name := strings.TrimSpace(identity.Name)
	host := normalizeHost(identity.BaseURL)

	matches := make([]Match, 0, len(cat.byModel[modelID]))
	for _, entry := range cat.byModel[modelID] {
		score := ScoreModelID
		switch {
		case slug != "" && strings.EqualFold(slug, entry.providerID):
			score = ScoreProviderID
		case host != "" && host == entry.apiHost:
			score = ScoreAPIHost
		case name != "" && strings.EqualFold(name, entry.providerName):
			score = ScoreProviderName
		}
		matches = append(matches, Match{
			ProviderID:      entry.providerID,
			ProviderName:    entry.providerName,
			ModelID:         entry.modelID,
			ModelName:       entry.modelName,
			Cost:            entry.cost,
			ContextWindow:   entry.contextWindow,
			MaxOutputTokens: entry.maxOutputTokens,
			Score:           score,
		})
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score < matches[j].Score
		}
		return matches[i].ProviderID < matches[j].ProviderID
	})
	if len(matches) > maxMatches {
		matches = matches[:maxMatches]
	}
	return matches
}

func (cat *catalog) allMatches(modelID string) []Match {
	entries := cat.byModel[modelID]
	matches := make([]Match, 0, len(entries))
	for _, entry := range entries {
		matches = append(matches, Match{
			ProviderID:      entry.providerID,
			ProviderName:    entry.providerName,
			ModelID:         entry.modelID,
			ModelName:       entry.modelName,
			Cost:            entry.cost,
			ContextWindow:   entry.contextWindow,
			MaxOutputTokens: entry.maxOutputTokens,
			Score:           ScoreModelID,
		})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].ProviderID < matches[j].ProviderID
	})
	return matches
}

func buildCatalog(payload map[string]apiProvider) *catalog {
	providerKeys := make([]string, 0, len(payload))
	for key := range payload {
		providerKeys = append(providerKeys, key)
	}
	sort.Strings(providerKeys)

	byModel := make(map[string][]catalogModel)
	seen := make(map[string]struct{})
	for _, key := range providerKeys {
		provider := payload[key]
		providerID := strings.TrimSpace(provider.ID)
		if providerID == "" {
			providerID = strings.TrimSpace(key)
		}
		if providerID == "" {
			continue
		}
		providerName := strings.TrimSpace(provider.Name)
		if providerName == "" {
			providerName = providerID
		}

		modelKeys := make([]string, 0, len(provider.Models))
		for id := range provider.Models {
			modelKeys = append(modelKeys, id)
		}
		sort.Strings(modelKeys)

		for _, modelKey := range modelKeys {
			model := provider.Models[modelKey]
			rawID := strings.TrimSpace(model.ID)
			if rawID == "" {
				rawID = strings.TrimSpace(modelKey)
			}
			modelID := normalizeModelID(rawID)
			if modelID == "" {
				continue
			}
			dedupeKey := providerID + "\x00" + modelID
			if _, ok := seen[dedupeKey]; ok {
				continue
			}
			seen[dedupeKey] = struct{}{}

			modelName := strings.TrimSpace(model.Name)
			if modelName == "" {
				modelName = modelID
			}
			var contextWindow, maxOutputTokens int
			if model.Limit != nil {
				contextWindow, maxOutputTokens = model.Limit.Context, model.Limit.Output
			}
			byModel[modelID] = append(byModel[modelID], catalogModel{
				providerID:      providerID,
				providerName:    providerName,
				apiHost:         normalizeHost(provider.API),
				modelID:         modelID,
				modelName:       modelName,
				cost:            model.Cost.modelCost(),
				contextWindow:   contextWindow,
				maxOutputTokens: maxOutputTokens,
			})
		}
	}
	return &catalog{byModel: byModel}
}

func (c *apiCost) modelCost() store.ModelCost {
	cost := store.ModelCost{Currency: "USD", Tiers: []store.CostTier{}}
	if c == nil {
		return cost
	}
	cost.Input = c.Input
	cost.Output = c.Output
	cost.CacheRead = c.CacheRead
	cost.CacheWrite = c.CacheWrite
	cost.Tiers = mapTiers(c.Tiers)
	return cost
}

func mapTiers(tiers []apiTier) []store.CostTier {
	out := make([]store.CostTier, 0, len(tiers))
	for _, tier := range tiers {
		if tier.Tier == nil || tier.Tier.Type != "context" || tier.Tier.Size <= 0 {
			continue
		}
		out = append(out, store.CostTier{
			InputTokensAbove: tier.Tier.Size,
			Input:            tier.Input,
			Output:           tier.Output,
			CacheRead:        tier.CacheRead,
			CacheWrite:       tier.CacheWrite,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].InputTokensAbove < out[j].InputTokensAbove
	})
	deduped := out[:0]
	for i, tier := range out {
		if i > 0 && tier.InputTokensAbove == deduped[len(deduped)-1].InputTokensAbove {
			continue
		}
		deduped = append(deduped, tier)
	}
	return deduped
}

type apiProvider struct {
	ID     string              `json:"id"`
	Name   string              `json:"name"`
	API    string              `json:"api"`
	Models map[string]apiModel `json:"models"`
}

type apiModel struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Cost  *apiCost  `json:"cost"`
	Limit *apiLimit `json:"limit"`
}

type apiCost struct {
	Input      float64   `json:"input"`
	Output     float64   `json:"output"`
	CacheRead  float64   `json:"cache_read"`
	CacheWrite float64   `json:"cache_write"`
	Tiers      []apiTier `json:"tiers"`
}

type apiTier struct {
	Input      float64      `json:"input"`
	Output     float64      `json:"output"`
	CacheRead  float64      `json:"cache_read"`
	CacheWrite float64      `json:"cache_write"`
	Tier       *apiTierSpec `json:"tier"`
}

type apiTierSpec struct {
	Type string `json:"type"`
	Size int    `json:"size"`
}

type apiLimit struct {
	Context int `json:"context"`
	Output  int `json:"output"`
}
