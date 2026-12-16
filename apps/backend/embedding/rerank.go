package embedding

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/httpclient"
)

// RerankModel is the cross-encoder the rerank server runs: it reads a search
// and one job's text together and scores how well the job answers it, which
// the embeddings (each text on its own) can't. English only (22M parameters,
// Apache 2.0, about 2 ms a job on a CPU), so the search reranks only the jobs
// written in English (directory/relevance.go, reorder). Served by the same
// Text Embeddings Inference as the embedding model (deploy/fleet/compose.yml).
const RerankModel = "cross-encoder/ms-marco-MiniLM-L-6-v2"

// RerankURLFrom is the rerank server (RERANK_URL, e.g. http://10.0.0.5:8081);
// empty: searches are not reranked.
func RerankURLFrom(env *config.Env) string {
	return strings.TrimRight(strings.TrimSpace(env.String("RERANK_URL", "")), "/")
}

// Reranker calls the rerank server's POST /rerank.
type Reranker struct {
	http *httpclient.Client
}

// NewReranker is the client for url; nil when there is no server.
func NewReranker(url string) *Reranker {
	if url == "" {
		return nil
	}
	return &Reranker{http: httpclient.BaseURL(url).AcceptJSON().EnsureSuccessful().Timeout(30 * time.Second)}
}

type rerankRequest struct {
	Query string   `json:"query"`
	Texts []string `json:"texts"`
	// Truncate cuts a text past the model's limit instead of refusing it.
	Truncate bool `json:"truncate"`
}

type rerankScore struct {
	Index int     `json:"index"`
	Score float64 `json:"score"`
}

// Scores is each text's score for the query, in the texts' order (higher is
// a better answer). The server answers best first; they are put back in
// order by the index each carries.
func (r *Reranker) Scores(ctx context.Context, query string, texts []string) ([]float64, error) {
	answers, err := r.http.JSON(rerankRequest{Query: query, Texts: texts, Truncate: true}).
		PostJSON[[]rerankScore](ctx, "/rerank")
	if err != nil {
		return nil, fmt.Errorf("rerank: %w", err)
	}
	scores := make([]float64, len(texts))
	seen := 0
	for _, a := range answers {
		if a.Index < 0 || a.Index >= len(texts) {
			return nil, fmt.Errorf("rerank: a score for text %d of %d", a.Index, len(texts))
		}
		scores[a.Index] = a.Score
		seen++
	}
	if seen != len(texts) {
		return nil, fmt.Errorf("rerank: %d scores for %d texts", seen, len(texts))
	}
	return scores, nil
}
