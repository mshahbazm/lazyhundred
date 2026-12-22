// Package embedding turns text into vectors for searching jobs by meaning:
// the settings (EMBED_*), the client for our embedding server (Hugging Face
// TEI running granite-embedding-97m-multilingual-r2 on its own spot server,
// deploy/fleet), and the texts a job is embedded from. The embedder
// (embedder.go) fills app.job_vectors from app.job_embed_queue; the job
// directory's relevance sort embeds the search words with the same client.
package embedding

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
)

// Model is the embedding model every stored vector comes from, kept on each
// row (job_vectors.model) so a change of model can find the rows to redo.
const Model = "granite-embedding-97m-multilingual-r2"

// Dimensions is the length of the model's vectors (halfvec(384) columns).
const Dimensions = 384

// maxInputs is TEI's default --max-client-batch-size: more texts in one
// request are refused, so a longer list goes in several.
const maxInputs = 32

// bulkInputs is how many texts the embedder sends in one request. The server
// answers in turn, so a search's words wait behind every text sent before
// them: two workers with 32 texts each held a search about 6 s (2026-12-22),
// far past its limit. The server computes some 8 long texts at a time anyway.
const bulkInputs = 4

// Config is the embedding settings, from the environment (restart to change).
type Config struct {
	// URL is the embedding server (EMBED_URL, e.g. http://10.0.0.5:8080).
	// Empty: nothing is embedded and searches rank by their words only.
	URL string
	// Workers: batches the embedder works on at once (EMBED_WORKERS, 2).
	Workers int
	// Batch: jobs one worker claims from the queue at a time (EMBED_BATCH, 32).
	Batch int
}

// ConfigFrom reads the settings; a bad number stops the app at startup.
func ConfigFrom(env *config.Env) Config {
	return Config{
		URL:     strings.TrimRight(strings.TrimSpace(env.String("EMBED_URL", "")), "/"),
		Workers: env.Value("EMBED_WORKERS", 2, atLeastOne("EMBED_WORKERS")),
		Batch:   env.Value("EMBED_BATCH", 32, atLeastOne("EMBED_BATCH")),
	}
}

func atLeastOne(key string) func(string) (int, error) {
	return func(raw string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || n < 1 {
			return 0, fmt.Errorf("%s must be a whole number ≥ 1, got %q", key, raw)
		}
		return n, nil
	}
}

// Client calls the embedding server's POST /embed.
type Client struct {
	http *httpclient.Client

	// recent holds the vectors of searches made lately (the same words are
	// searched again and again, and a vector costs a round trip to the embed
	// server): at most recentMax, one dropped at random when it is full.
	mu     sync.Mutex
	recent map[string]db.Vector
}

// recentMax is how many search vectors a client keeps (384 floats each, 1.5 KB).
const recentMax = 2000

// New is the client for cfg.URL; nil when no server is set.
func New(cfg Config) *Client {
	if cfg.URL == "" {
		return nil
	}
	// 60 s covers a full request of long texts on a busy 2-core server; a
	// search passes a much shorter deadline in its context.
	return &Client{
		http:   httpclient.BaseURL(cfg.URL).AcceptJSON().EnsureSuccessful().Timeout(60 * time.Second),
		recent: map[string]db.Vector{},
	}
}

// embedRequest is TEI's /embed body: normalized vectors (cosine = dot
// product), and texts past the model's 512 tokens cut rather than refused.
type embedRequest struct {
	Inputs    []string `json:"inputs"`
	Normalize bool     `json:"normalize"`
	Truncate  bool     `json:"truncate"`
}

// Embed is one vector per text, in the texts' order. Texts are sent shortest
// first, at most maxInputs a request, so each request pads its texts little.
func (c *Client) Embed(ctx context.Context, texts []string) ([]db.Vector, error) {
	return c.embed(ctx, texts, maxInputs)
}

// EmbedBulk is Embed for the queue's jobs, which nobody is waiting for: few
// texts a request, so searches get their turn in between.
func (c *Client) EmbedBulk(ctx context.Context, texts []string) ([]db.Vector, error) {
	return c.embed(ctx, texts, bulkInputs)
}

func (c *Client) embed(ctx context.Context, texts []string, perRequest int) ([]db.Vector, error) {
	order := make([]int, len(texts))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(len(texts[a]), len(texts[b])) })

	out := make([]db.Vector, len(texts))
	for chunk := range slices.Chunk(order, perRequest) {
		inputs := make([]string, len(chunk))
		for i, at := range chunk {
			inputs[i] = texts[at]
		}
		vectors, err := c.http.JSON(embedRequest{Inputs: inputs, Normalize: true, Truncate: true}).
			PostJSON[[][]float32](ctx, "/embed")
		if err != nil {
			return nil, fmt.Errorf("embedding: %w", err)
		}
		if len(vectors) != len(inputs) {
			return nil, fmt.Errorf("embedding: %d vectors for %d texts", len(vectors), len(inputs))
		}
		for i, at := range chunk {
			if len(vectors[i]) != Dimensions {
				return nil, fmt.Errorf("embedding: a vector of %d dimensions, want %d", len(vectors[i]), Dimensions)
			}
			out[at] = vectors[i]
		}
	}
	return out, nil
}

// Query is the vector of a person's search words. The model takes no query
// prefix: the words are embedded as they are.
func (c *Client) Query(ctx context.Context, words string) (db.Vector, error) {
	c.mu.Lock()
	vector, ok := c.recent[words]
	c.mu.Unlock()
	if ok {
		return vector, nil
	}
	vectors, err := c.Embed(ctx, []string{words})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if len(c.recent) >= recentMax {
		for old := range c.recent {
			delete(c.recent, old)
			break
		}
	}
	c.recent[words] = vectors[0]
	c.mu.Unlock()
	return vectors[0], nil
}
