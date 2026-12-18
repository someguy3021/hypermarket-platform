// Package postgres is the catalog's secondary adapter: it implements the
// use case Repository port on top of pgx and owns the SQL schema and
// migrations. Keyset (cursor) pagination orders by (created_at, id) — stable
// under inserts and immune to the offset pagination drift problem.
package postgres

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// ProductRepository implements catalog.Repository. The optional embedder
// feeds the semantic half of hybrid search; nil keeps the service
// lexical-only (graceful degradation, roadmap stage E1).
type ProductRepository struct {
	pool     *pgxpool.Pool
	embedder catalog.Embedder
	log      *slog.Logger
}

// NewProductRepository wires the repository to a shared pgx pool. embedder
// may be nil; log must not be.
func NewProductRepository(pool *pgxpool.Pool, embedder catalog.Embedder, log *slog.Logger) *ProductRepository {
	if log == nil {
		log = slog.Default()
	}
	return &ProductRepository{pool: pool, embedder: embedder, log: log}
}

// Small aliases over the pgx scanning interfaces so helper signatures stay
// readable across this package.
type pgxRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

type pgxRow interface {
	Scan(dest ...any) error
}

const productColumns = `id, sku, title, description, brand, category, price_minor, currency, image_url, merchant_id, created_at, CASE WHEN boost_until > now() THEN boost_until ELSE NULL END AS boost_until`

func (r *ProductRepository) List(ctx context.Context, q catalog.ListQuery) (catalog.Page, error) {
	var cursorTime time.Time
	var cursorID string
	// The legacy decode runs only for the plain keyset: boost-first pages
	// carry their own b0/b1 cursor format (see decodeBoostCursor).
	if q.Cursor != "" && !q.BoostFirst {
		var err error
		cursorTime, cursorID, err = decodeCursor(q.Cursor)
		if err != nil {
			return catalog.Page{}, fmt.Errorf("%w: bad page token", catalog.ErrInvalidQuery)
		}
	}

	query := `SELECT ` + productColumns + ` FROM products`
	var conds []string
	var args []any
	if q.Category != "" {
		args = append(args, q.Category)
		conds = append(conds, fmt.Sprintf("category = $%d", len(args)))
	}
	if q.MerchantID != "" {
		args = append(args, q.MerchantID)
		conds = append(conds, fmt.Sprintf("merchant_id = $%d", len(args)))
	}
	// Boost-first keeps its own keyset: (boosted, created_at, id). The
	// boosted boundary is evaluated per query, so a promotion expiring
	// mid-scroll may shift a row by one page — acceptable for a demo.
	if q.BoostFirst {
		if q.Cursor != "" {
			var boosted bool
			var err error
			boosted, cursorTime, cursorID, err = decodeBoostCursor(q.Cursor)
			if err != nil {
				return catalog.Page{}, fmt.Errorf("%w: bad page token", catalog.ErrInvalidQuery)
			}
			args = append(args, boosted, cursorTime, cursorID)
			conds = append(conds, fmt.Sprintf(
				"(COALESCE(boost_until > now(), false), created_at, id) < ($%d, $%d, $%d)", len(args)-2, len(args)-1, len(args)))
		}
		if len(conds) > 0 {
			query += " WHERE " + strings.Join(conds, " AND ")
		}
		args = append(args, q.Limit+1)
		query += fmt.Sprintf(
			" ORDER BY COALESCE(boost_until > now(), false) DESC, created_at DESC, id DESC LIMIT $%d", len(args))
	} else {
		if q.Cursor != "" {
			args = append(args, cursorTime, cursorID)
			conds = append(conds, fmt.Sprintf("(created_at, id) < ($%d, $%d)", len(args)-1, len(args)))
		}
		if len(conds) > 0 {
			query += " WHERE " + strings.Join(conds, " AND ")
		}
		// Fetch one extra row to detect the next page in a single query.
		args = append(args, q.Limit+1)
		query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return catalog.Page{}, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]product.Product, 0, q.Limit)
	var lastCreated time.Time
	var lastBoosted bool
	for rows.Next() {
		p, created, err := scanProduct(rows)
		if err != nil {
			return catalog.Page{}, err
		}
		items = append(items, p)
		lastCreated = created
		// The cursor must encode the LAST row's boosted state — reset per row.
		lastBoosted = p.BoostUntil != ""
	}
	if err := rows.Err(); err != nil {
		return catalog.Page{}, fmt.Errorf("list products: %w", err)
	}

	var next string
	if len(items) > q.Limit {
		items = items[:q.Limit]
		if q.BoostFirst {
			next = encodeBoostCursor(lastBoosted, lastCreated, items[len(items)-1].ID)
		} else {
			next = encodeCursor(lastCreated, items[len(items)-1].ID)
		}
	}
	return catalog.Page{Items: items, NextCursor: next}, nil
}

// Similar implements catalog.Repository: nearest neighbours by the cosine
// distance between stored embeddings (pgvector <=>). Products without an
// embedding — and the anchor itself — are absent from the result.
func (r *ProductRepository) Similar(ctx context.Context, id string, limit int) ([]product.Product, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, product.ErrNotFound
	}
	rows, err := r.pool.Query(ctx,
		`SELECT `+productColumns+`
		   FROM products
		  WHERE id <> $1 AND embedding IS NOT NULL
		  ORDER BY embedding <=> (SELECT embedding FROM products WHERE id = $1)
		  LIMIT $2`, uid, limit)
	if err != nil {
		return nil, fmt.Errorf("similar products: %w", err)
	}
	defer rows.Close()

	items := make([]product.Product, 0, limit)
	for rows.Next() {
		p, _, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("similar products: %w", err)
	}
	return items, nil
}

func (r *ProductRepository) Get(ctx context.Context, id string) (product.Product, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return product.Product{}, product.ErrNotFound
	}
	row := r.pool.QueryRow(ctx,
		`SELECT `+productColumns+` FROM products WHERE id = $1`, uid)
	p, _, err := scanProduct(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return product.Product{}, product.ErrNotFound
	}
	if err != nil {
		return product.Product{}, fmt.Errorf("get product: %w", err)
	}
	// Enrich with taxonomy attributes (assistant tools render the keyed map,
	// the storefront renders the display list).
	attrs, err := r.GetProductAttributes(ctx, p.ID)
	if err != nil {
		return product.Product{}, err
	}
	if len(attrs) > 0 {
		keyed := make(map[string]taxonomy.AttributeValue, len(attrs))
		for _, a := range attrs {
			keyed[a.Key] = a.Value
		}
		p.Attributes = keyed
		p.AttributeList = attrs
	}
	return p, nil
}

// GetBySkus implements catalog.Repository: one batched lookup by the SKU
// list; SKUs without a row are absent from the result (checkout treats
// them as invalid items).
func (r *ProductRepository) GetBySkus(ctx context.Context, skus []string) ([]product.Product, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+productColumns+` FROM products WHERE sku = ANY($1)`, skus)
	if err != nil {
		return nil, fmt.Errorf("get products by skus: %w", err)
	}
	defer rows.Close()

	items := make([]product.Product, 0, len(skus))
	for rows.Next() {
		p, _, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get products by skus: %w", err)
	}
	return items, nil
}

// rowScanner abstracts pgx.Row and pgx.Rows for one shared scanning routine.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanProduct(r rowScanner) (product.Product, time.Time, error) {
	var (
		id          uuid.UUID
		sku         string
		title       string
		description string
		brand       string
		category    string
		priceMinor  int64
		currency    string
		imageURL    string
		merchantID  uuid.NullUUID
		createdAt   time.Time
	)
	var boostUntil *time.Time
	if err := r.Scan(&id, &sku, &title, &description, &brand, &category,
		&priceMinor, &currency, &imageURL, &merchantID, &createdAt, &boostUntil); err != nil {
		return product.Product{}, time.Time{}, err
	}
	p, err := product.New(id.String(), sku, title, description, brand, category,
		product.Money{MinorUnits: priceMinor, Currency: currency}, imageURL)
	if err != nil {
		// A row that violates domain invariants is a data corruption bug,
		// not a client-facing error.
		return product.Product{}, time.Time{}, fmt.Errorf("scan product %s: %w", sku, err)
	}
	if merchantID.Valid {
		p.MerchantID = merchantID.UUID.String()
	}
	if boostUntil != nil {
		p.BoostUntil = boostUntil.UTC().Format(time.RFC3339)
	}
	return p, createdAt, nil
}

// scanProductWithScore is scanProduct for the search page query, which
// appends one trailing hybrid-score column that is scanned and discarded.
func scanProductWithScore(r rowScanner) (product.Product, time.Time, error) {
	var (
		id          uuid.UUID
		sku         string
		title       string
		description string
		brand       string
		category    string
		priceMinor  int64
		currency    string
		imageURL    string
		merchantID  uuid.NullUUID
		createdAt   time.Time
		boostUntil  *time.Time
		score       float64
	)
	if err := r.Scan(&id, &sku, &title, &description, &brand, &category,
		&priceMinor, &currency, &imageURL, &merchantID, &createdAt, &boostUntil, &score); err != nil {
		return product.Product{}, time.Time{}, err
	}
	p, err := product.New(id.String(), sku, title, description, brand, category,
		product.Money{MinorUnits: priceMinor, Currency: currency}, imageURL)
	if err != nil {
		return product.Product{}, time.Time{}, fmt.Errorf("scan product %s: %w", sku, err)
	}
	if merchantID.Valid {
		p.MerchantID = merchantID.UUID.String()
	}
	if boostUntil != nil {
		p.BoostUntil = boostUntil.UTC().Format(time.RFC3339)
	}
	return p, createdAt, nil
}

// Cursor codec: base64("<unix_nano>|<id>"). Opaque to clients, cheap to
// decode, and stable as long as the keyset stays (created_at, id).
func encodeCursor(createdAt time.Time, id string) string {
	token := strconv.FormatInt(createdAt.UnixNano(), 10) + "|" + id
	return base64.StdEncoding.EncodeToString([]byte(token))
}

// Boosted-cursor codec: base64("b<0|1>|<unix_nano>|<id>") — the keyset is
// (boosted, created_at, id) while the feed leads with promoted cards.
func encodeBoostCursor(boosted bool, createdAt time.Time, id string) string {
	b := "b0"
	if boosted {
		b = "b1"
	}
	token := b + "|" + strconv.FormatInt(createdAt.UnixNano(), 10) + "|" + id
	// URLEncoding: '+' or '/' inside a query string would be mangled.
	return base64.URLEncoding.EncodeToString([]byte(token))
}

func decodeBoostCursor(token string) (bool, time.Time, string, error) {
	raw, err := base64.URLEncoding.DecodeString(token)
	if err != nil {
		return false, time.Time{}, "", err
	}
	parts := strings.SplitN(string(raw), "|", 3)
	if len(parts) != 3 || (parts[0] != "b0" && parts[0] != "b1") {
		return false, time.Time{}, "", errors.New("malformed boost cursor")
	}
	nanos, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return false, time.Time{}, "", errors.New("malformed boost cursor timestamp")
	}
	return parts[0] == "b1", time.Unix(0, nanos).UTC(), parts[2], nil
}

func decodeCursor(token string) (time.Time, string, error) {
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return time.Time{}, "", err
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", errors.New("malformed cursor")
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, "", errors.New("malformed cursor timestamp")
	}
	return time.Unix(0, nanos).UTC(), parts[1], nil
}

// Boost activates paid promotion for one merchant card (S7):
// ownership-scoped UPDATE returning the fresh card.
func (r *ProductRepository) Boost(ctx context.Context, productID, merchantID string, days int) (product.Product, error) {
	uid, err := uuid.Parse(productID)
	if err != nil {
		return product.Product{}, product.ErrNotFound
	}
	mid, err := uuid.Parse(merchantID)
	if err != nil {
		return product.Product{}, fmt.Errorf("%w: merchant id must be a UUID", catalog.ErrInvalidQuery)
	}
	row := r.pool.QueryRow(ctx,
		`UPDATE products SET boost_until = now() + make_interval(days => $1)
		  WHERE id = $2 AND merchant_id = $3
		  RETURNING `+productColumns+`, created_at`, days, uid, mid)
	p, _, err := scanProduct(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return product.Product{}, product.ErrNotFound
	}
	if err != nil {
		return product.Product{}, fmt.Errorf("boost product: %w", err)
	}
	return p, nil
}

// Create implements catalog.Repository: insert a merchant-owned product.
// Duplicate SKUs surface as ErrInvalidQuery (unique index violation).
func (r *ProductRepository) Create(ctx context.Context, p product.Product) (product.Product, error) {
	var (
		id        uuid.UUID
		createdAt time.Time
	)
	uid, parseErr := uuid.Parse(p.ID)
	if parseErr != nil {
		uid = uuid.New()
	}
	merchantID := uuid.NullUUID{}
	if p.MerchantID != "" {
		mid, err := uuid.Parse(p.MerchantID)
		if err != nil {
			return product.Product{}, fmt.Errorf("%w: bad merchant id", catalog.ErrInvalidQuery)
		}
		merchantID = uuid.NullUUID{UUID: mid, Valid: true}
	}
	err := r.pool.QueryRow(ctx,
		`INSERT INTO products (id, sku, title, description, brand, category, price_minor, currency, image_url, merchant_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING id, created_at`,
		uid, p.SKU, p.Title, p.Description, p.Brand, p.Category,
		p.Price.MinorUnits, p.Price.Currency, p.ImageURL, merchantID).
		Scan(&id, &createdAt)
	if err != nil {
		return product.Product{}, fmt.Errorf("create product: %w", err)
	}
	p.ID = id.String()
	return p, nil
}

// UpdatePrice implements catalog.Repository: ownership-scoped price patch.
func (r *ProductRepository) Update(ctx context.Context, p product.Product) (product.Product, error) {
	uid, err := uuid.Parse(p.ID)
	if err != nil {
		return product.Product{}, product.ErrNotFound
	}
	tag, err := r.pool.Exec(ctx,
		`UPDATE products SET
		    title = COALESCE(NULLIF($3, ''), title),
		    description = COALESCE(NULLIF($4, ''), description),
		    price_minor = COALESCE($5, price_minor)
		  WHERE id = $1 AND ($2::uuid IS NULL OR merchant_id = $2::uuid)`,
		uid, p.MerchantID, p.Title, p.Description, nullablePrice(p.Price.MinorUnits))
	if err != nil {
		return product.Product{}, fmt.Errorf("update product: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return product.Product{}, product.ErrNotFound
	}
	return r.Get(ctx, p.ID)
}

func nullablePrice(minor int64) *int64 {
	return &minor
}
