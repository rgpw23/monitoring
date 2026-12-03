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

// IndexRepository — PostgreSQL-реализация агрегированных индексов.
type IndexRepository struct {
	db *sql.DB
}

// NewIndexRepository создаёт репозиторий индексов.
func NewIndexRepository(db *sql.DB) *IndexRepository {
	return &IndexRepository{db: db}
}

var _ domain.IndexRepository = (*IndexRepository)(nil)

const indexColumns = `id, captured_at, cpi, steam_rate, case_price, key_price, accessibility, items_count`

// Save сохраняет один срез индексов.
func (r *IndexRepository) Save(ctx context.Context, s domain.IndexSnapshot) error {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO index_snapshots (captured_at, cpi, steam_rate, case_price, key_price, accessibility, items_count)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (captured_at) DO UPDATE SET
			cpi = EXCLUDED.cpi,
			steam_rate = EXCLUDED.steam_rate,
			case_price = EXCLUDED.case_price,
			key_price = EXCLUDED.key_price,
			accessibility = EXCLUDED.accessibility,
			items_count = EXCLUDED.items_count
		RETURNING id`,
		s.CapturedAt, s.CPI, s.SteamRate, s.CasePriceUSD, s.KeyPriceUSD, s.Accessibility, s.ItemsCount,
	).Scan(&s.ID)
	if err != nil {
		return fmt.Errorf("save index: %w", err)
	}
	return nil
}

// SaveBatch сохраняет пакет агрегированных срезов в одной транзакции.
func (r *IndexRepository) SaveBatch(ctx context.Context, snapshots []domain.IndexSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin index batch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const chunkSize = 300
	for start := 0; start < len(snapshots); start += chunkSize {
		end := min(start+chunkSize, len(snapshots))
		chunk := snapshots[start:end]

		var (
			values strings.Builder
			args   = make([]any, 0, len(chunk)*7)
		)
		for i, s := range chunk {
			if i > 0 {
				values.WriteString(", ")
			}
			n := len(args)
			values.WriteString(fmt.Sprintf("($%d, $%d, $%d, $%d, $%d, $%d, $%d)",
				n+1, n+2, n+3, n+4, n+5, n+6, n+7))
			args = append(args, s.CapturedAt, s.CPI, s.SteamRate, s.CasePriceUSD, s.KeyPriceUSD, s.Accessibility, s.ItemsCount)
		}
		query := `INSERT INTO index_snapshots
			(captured_at, cpi, steam_rate, case_price, key_price, accessibility, items_count)
			VALUES ` + values.String() + `
			ON CONFLICT (captured_at) DO NOTHING`
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert index batch: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit index batch: %w", err)
	}
	return nil
}

// Latest возвращает последний срез индексов.
func (r *IndexRepository) Latest(ctx context.Context) (*domain.IndexSnapshot, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+indexColumns+` FROM index_snapshots ORDER BY captured_at DESC LIMIT 1`)
	return scanIndexRow(row)
}

// First возвращает самый ранний срез индексов.
func (r *IndexRepository) First(ctx context.Context) (*domain.IndexSnapshot, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+indexColumns+` FROM index_snapshots ORDER BY captured_at ASC LIMIT 1`)
	return scanIndexRow(row)
}

// AtOrBefore возвращает ближайший срез не позже указанного момента.
func (r *IndexRepository) AtOrBefore(ctx context.Context, at time.Time) (*domain.IndexSnapshot, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+indexColumns+` FROM index_snapshots
		 WHERE captured_at <= $1 ORDER BY captured_at DESC LIMIT 1`, at)
	return scanIndexRow(row)
}

// ListSince возвращает срезы индексов с указанного момента по возрастанию времени.
func (r *IndexRepository) ListSince(ctx context.Context, since time.Time) ([]domain.IndexSnapshot, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+indexColumns+` FROM index_snapshots
		 WHERE captured_at >= $1 ORDER BY captured_at ASC`, since)
	if err != nil {
		return nil, fmt.Errorf("list indexes: %w", err)
	}
	defer rows.Close()

	result := make([]domain.IndexSnapshot, 0, 512)
	for rows.Next() {
		var s domain.IndexSnapshot
		if err := rows.Scan(&s.ID, &s.CapturedAt, &s.CPI, &s.SteamRate, &s.CasePriceUSD,
			&s.KeyPriceUSD, &s.Accessibility, &s.ItemsCount); err != nil {
			return nil, fmt.Errorf("scan index: %w", err)
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

// Count возвращает число агрегированных срезов.
func (r *IndexRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM index_snapshots`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count indexes: %w", err)
	}
	return n, nil
}

func scanIndexRow(row itemScanner) (*domain.IndexSnapshot, error) {
	var s domain.IndexSnapshot
	err := row.Scan(&s.ID, &s.CapturedAt, &s.CPI, &s.SteamRate, &s.CasePriceUSD,
		&s.KeyPriceUSD, &s.Accessibility, &s.ItemsCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("scan index: %w", err)
	}
	return &s, nil
}

// BaselineRepository — PostgreSQL-хранилище базовых цен корзины.
type BaselineRepository struct {
	db *sql.DB
}

// NewBaselineRepository создаёт репозиторий базовых цен.
func NewBaselineRepository(db *sql.DB) *BaselineRepository {
	return &BaselineRepository{db: db}
}

var _ domain.BaselineRepository = (*BaselineRepository)(nil)

// All возвращает базовые цены всех предметов корзины.
func (r *BaselineRepository) All(ctx context.Context) (map[int64]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT item_id, price_cents FROM basket_baselines`)
	if err != nil {
		return nil, fmt.Errorf("list baselines: %w", err)
	}
	defer rows.Close()

	result := make(map[int64]int64)
	for rows.Next() {
		var (
			id    int64
			price int64
		)
		if err := rows.Scan(&id, &price); err != nil {
			return nil, fmt.Errorf("scan baseline: %w", err)
		}
		result[id] = price
	}
	return result, rows.Err()
}

// Ensure фиксирует базовые цены для предметов, у которых их ещё нет.
func (r *BaselineRepository) Ensure(ctx context.Context, prices map[int64]int64, fixedAt time.Time) error {
	if len(prices) == 0 {
		return nil
	}
	var (
		values strings.Builder
		args   = make([]any, 0, len(prices)*3)
		i      int
	)
	for itemID, price := range prices {
		if price <= 0 {
			continue
		}
		if i > 0 {
			values.WriteString(", ")
		}
		n := len(args)
		values.WriteString(fmt.Sprintf("($%d, $%d, $%d)", n+1, n+2, n+3))
		args = append(args, itemID, price, fixedAt)
		i++
	}
	if i == 0 {
		return nil
	}
	query := `INSERT INTO basket_baselines (item_id, price_cents, fixed_at)
		VALUES ` + values.String() + ` ON CONFLICT (item_id) DO NOTHING`
	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("ensure baselines: %w", err)
	}
	return nil
}
