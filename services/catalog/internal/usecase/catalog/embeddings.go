package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
)

// EmbeddingIndexer backfills the semantic search index: products written
// without an embedding (seeds, admin imports) are embedded in small batches
// through the Embedder port. The loop degrades to a no-op when no embedder
// is configured — lexical search keeps working (roadmap stage E1).
type EmbeddingIndexer struct {
	sink     EmbeddingSink
	embedder Embedder
	log      *slog.Logger
	// Interval between passes; Batch caps one pass's work.
	interval time.Duration
	batch    int
}

// NewEmbeddingIndexer wires the backfill loop. embedder may be nil — the
// indexer then does nothing until stopped.
func NewEmbeddingIndexer(sink EmbeddingSink, embedder Embedder, log *slog.Logger,
	interval time.Duration, batch int) *EmbeddingIndexer {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if batch <= 0 {
		batch = 64
	}
	return &EmbeddingIndexer{sink: sink, embedder: embedder, log: log, interval: interval, batch: batch}
}

// Run drives the backfill until ctx is cancelled. One failing pass is logged
// and retried on the next tick; a missing embedder ends the loop cleanly.
func (ix *EmbeddingIndexer) Run(ctx context.Context) {
	if ix.embedder == nil {
		ix.log.Info("embedding indexer: no embedder configured, staying lexical-only")
		<-ctx.Done()
		return
	}
	ticker := time.NewTicker(ix.interval)
	defer ticker.Stop()
	ix.log.Info("embedding indexer started", "interval", ix.interval, "batch", ix.batch)
	for {
		// First pass runs immediately so a fresh stack gets its index fast.
		if err := ix.pass(ctx); err != nil {
			ix.log.Warn("embedding indexer pass failed", "error", err)
		}
		select {
		case <-ctx.Done():
			ix.log.Info("embedding indexer stopped")
			return
		case <-ticker.C:
		}
	}
}

// pass embeds one batch of products; nil result means nothing to do.
func (ix *EmbeddingIndexer) pass(ctx context.Context) error {
	ctx, done := obs.Span(ctx, "catalog.EmbeddingIndexer.pass")
	defer done()

	batch, err := ix.sink.ProductsWithoutEmbedding(ctx, ix.batch)
	if err != nil {
		return fmt.Errorf("fetch products without embedding: %w", err)
	}
	if len(batch) == 0 {
		return nil
	}

	texts := make([]string, len(batch))
	for i, p := range batch {
		texts[i] = embedText(p)
	}
	vectors, err := ix.embedder.Embed(ctx, texts)
	if err != nil {
		return fmt.Errorf("embed batch of %d: %w", len(batch), err)
	}
	if len(vectors) != len(batch) {
		return fmt.Errorf("embedder returned %d vectors for %d texts", len(vectors), len(batch))
	}
	for i, p := range batch {
		if err := ix.sink.SaveEmbedding(ctx, p.ID, vectors[i]); err != nil {
			if errors.Is(err, context.Canceled) {
				return err
			}
			return fmt.Errorf("save embedding %s: %w", p.SKU, err)
		}
	}
	ix.log.Info("embedding indexer pass done", "embedded", len(batch))
	return nil
}

// embedText is the canonical text a product is embedded from.
func embedText(p product.Product) string {
	return p.Title + " " + p.Brand + " " + p.Description
}
