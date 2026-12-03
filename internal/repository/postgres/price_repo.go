package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"cs2economy/internal/domain"
)

// PriceRepository — PostgreSQL-реализация временных рядов котировок.
type PriceRepository struct {
	db *sql.DB
}

// NewPriceRepository создаёт репозиторий котировок.
func NewPriceRepository(db *sql.DB) *PriceRepository {
	return &PriceRepository{db: db}
}

var _ domain.PriceRepository = (*PriceRepository)(nil)

// SaveBatch атомарно сохраняет пакет котировок.
func (r *PriceRepository) SaveBatch(ctx context.Context, snapshots []domain.PriceSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin price batch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const chunkSize = 500
	for start := 0; start < len(snapshots); start += chunkSize {
		end := min(start+chunkSize, len(snapshots))
		chunk := snapshots[start:end]

		var (
			values strings.Builder
			args   = make([]any, 0, len(chunk)*5)
		)
		for i, s := range chunk {
			if i > 0 {
				values.WriteString(", ")
			}
			n := len(args)
			values.WriteString(fmt.Sprintf("($%d, $%d, $%d, $%d, $%d)", n+1, n+2, n+3, n+4, n+5))
			args = append(args, s.ItemID, string(s.Source), s.PriceCents, s.Volume, s.CapturedAt)
		}
		query := `INSERT INTO price_snapshots (item_id, source, price_cents, volume, captured_at)
			VALUES ` + values.String() + `
			ON CONFLICT (item_id, source, captured_at)
			DO UPDATE SET price_cents = EXCLUDED.price_cents, volume = EXCLUDED.volume`
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert price batch: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit price batch: %w", err)
	}
	return nil
}

// Quotes возвращает предметы вместе с последними котировками и ценой
// на момент previousAt (для расчёта изменения за период).
func (r *PriceRepository) Quotes(ctx context.Context, f domain.ItemFilter, previousAt time.Time) ([]domain.ItemQuote, error) {
	var (
		q    strings.Builder
		args []any
	)
	q.WriteString(`
		SELECT i.id, i.market_hash_name, i.display_name, i.category, i.weight,
		       i.in_basket, i.monitored, i.icon_url, i.created_at, i.updated_at,
		       s.id, s.price_cents, s.volume, s.captured_at,
		       c.id, c.price_cents, c.volume, c.captured_at,
		       ps.id, ps.price_cents, ps.volume, ps.captured_at,
		       pc.id, pc.price_cents, pc.volume, pc.captured_at
		FROM items i
		LEFT JOIN LATERAL (
			SELECT id, price_cents, volume, captured_at
			FROM price_snapshots
			WHERE item_id = i.id AND source = 'steam'
			ORDER BY captured_at DESC LIMIT 1
		) s ON TRUE
		LEFT JOIN LATERAL (
			SELECT id, price_cents, volume, captured_at
			FROM price_snapshots
			WHERE item_id = i.id AND source = 'csfloat'
			ORDER BY captured_at DESC LIMIT 1
		) c ON TRUE
		LEFT JOIN LATERAL (
			SELECT id, price_cents, volume, captured_at
			FROM price_snapshots
			WHERE item_id = i.id AND source = 'steam' AND captured_at <= $1
			ORDER BY captured_at DESC LIMIT 1
		) ps ON TRUE
		LEFT JOIN LATERAL (
			SELECT id, price_cents, volume, captured_at
			FROM price_snapshots
			WHERE item_id = i.id AND source = 'csfloat' AND captured_at <= $1
			ORDER BY captured_at DESC LIMIT 1
		) pc ON TRUE
		WHERE 1 = 1`)
	args = append(args, previousAt)

	if f.ID > 0 {
		args = append(args, f.ID)
		q.WriteString(fmt.Sprintf(" AND i.id = $%d", len(args)))
	}
	if f.Category != "" {
		args = append(args, string(f.Category))
		q.WriteString(fmt.Sprintf(" AND i.category = $%d", len(args)))
	}
	if term := strings.TrimSpace(f.Search); term != "" {
		args = append(args, "%"+escapeLike(term)+"%")
		q.WriteString(fmt.Sprintf(
			" AND (i.display_name ILIKE $%d ESCAPE '\\' OR i.market_hash_name ILIKE $%d ESCAPE '\\')",
			len(args), len(args),
		))
	}
	if f.OnlyBasket {
		q.WriteString(" AND i.in_basket")
	}
	if f.OnlyMonitored {
		q.WriteString(" AND i.monitored")
	}
	q.WriteString(" ORDER BY i.monitored DESC, i.in_basket DESC, i.weight DESC, i.display_name ASC")

	rows, err := r.db.QueryContext(ctx, q.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("list quotes: %w", err)
	}
	defer rows.Close()

	quotes := make([]domain.ItemQuote, 0, 32)
	for rows.Next() {
		quote, err := scanQuote(rows)
		if err != nil {
			return nil, err
		}
		quotes = append(quotes, quote)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list quotes: %w", err)
	}
	return quotes, nil
}

// History возвращает котировки предмета с указанного момента.
func (r *PriceRepository) History(ctx context.Context, itemID int64, since time.Time) ([]domain.PriceSnapshot, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, item_id, source, price_cents, volume, captured_at
		FROM price_snapshots
		WHERE item_id = $1 AND captured_at >= $2
		ORDER BY captured_at ASC`, itemID, since)
	if err != nil {
		return nil, fmt.Errorf("price history: %w", err)
	}
	defer rows.Close()

	result := make([]domain.PriceSnapshot, 0, 512)
	for rows.Next() {
		var (
			s      domain.PriceSnapshot
			source string
		)
		if err := rows.Scan(&s.ID, &s.ItemID, &source, &s.PriceCents, &s.Volume, &s.CapturedAt); err != nil {
			return nil, fmt.Errorf("scan price history: %w", err)
		}
		s.Source = domain.Source(source)
		result = append(result, s)
	}
	return result, rows.Err()
}

// PriceAtOrBefore возвращает ближайший срез не позже указанного момента.
func (r *PriceRepository) PriceAtOrBefore(ctx context.Context, itemID int64, source domain.Source, at time.Time) (*domain.PriceSnapshot, error) {
	var s domain.PriceSnapshot
	err := r.db.QueryRowContext(ctx, `
		SELECT id, item_id, source, price_cents, volume, captured_at
		FROM price_snapshots
		WHERE item_id = $1 AND source = $2 AND captured_at <= $3
		ORDER BY captured_at DESC LIMIT 1`, itemID, string(source), at,
	).Scan(&s.ID, &s.ItemID, &s.Source, &s.PriceCents, &s.Volume, &s.CapturedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("price at or before: %w", err)
	}
	return &s, nil
}

// Count возвращает общее число котировок.
func (r *PriceRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM price_snapshots`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count prices: %w", err)
	}
	return n, nil
}

func scanQuote(rows *sql.Rows) (domain.ItemQuote, error) {
	var (
		quote    domain.ItemQuote
		category string
	)
	var (
		sID, sPrice, sVolume sql.NullInt64
		sAt                  sql.NullTime
		cID, cPrice, cVolume sql.NullInt64
		cAt                  sql.NullTime
		psID, psPrice, psVol sql.NullInt64
		psAt                 sql.NullTime
		pcID, pcPrice, pcVol sql.NullInt64
		pcAt                 sql.NullTime
	)
	err := rows.Scan(
		&quote.Item.ID, &quote.Item.MarketHashName, &quote.Item.DisplayName, &category,
		&quote.Item.Weight, &quote.Item.InBasket, &quote.Item.Monitored, &quote.Item.IconURL,
		&quote.Item.CreatedAt, &quote.Item.UpdatedAt,
		&sID, &sPrice, &sVolume, &sAt,
		&cID, &cPrice, &cVolume, &cAt,
		&psID, &psPrice, &psVol, &psAt,
		&pcID, &pcPrice, &pcVol, &pcAt,
	)
	if err != nil {
		return domain.ItemQuote{}, fmt.Errorf("scan quote: %w", err)
	}
	quote.Item.Category = domain.Category(category)
	quote.Steam = nullableSnapshot(quote.Item.ID, domain.SourceSteam, sID, sPrice, sVolume, sAt)
	quote.CSFloat = nullableSnapshot(quote.Item.ID, domain.SourceCSFloat, cID, cPrice, cVolume, cAt)
	quote.SteamPrev = nullableSnapshot(quote.Item.ID, domain.SourceSteam, psID, psPrice, psVol, psAt)
	quote.CSFloatPrev = nullableSnapshot(quote.Item.ID, domain.SourceCSFloat, pcID, pcPrice, pcVol, pcAt)
	return quote, nil
}

func nullableSnapshot(itemID int64, source domain.Source, id, price, volume sql.NullInt64, at sql.NullTime) *domain.PriceSnapshot {
	if !id.Valid || !price.Valid || !at.Valid {
		return nil
	}
	return &domain.PriceSnapshot{
		ID:         id.Int64,
		ItemID:     itemID,
		Source:     source,
		PriceCents: price.Int64,
		Volume:     volume.Int64,
		CapturedAt: at.Time,
	}
}
