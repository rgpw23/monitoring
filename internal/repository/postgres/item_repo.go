package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"cs2economy/internal/domain"
)

// ItemRepository — PostgreSQL-реализация справочника предметов.
type ItemRepository struct {
	db *sql.DB
}

// NewItemRepository создаёт репозиторий предметов.
func NewItemRepository(db *sql.DB) *ItemRepository {
	return &ItemRepository{db: db}
}

var _ domain.ItemRepository = (*ItemRepository)(nil)

const itemColumns = `id, market_hash_name, display_name, category, weight, in_basket, monitored, icon_url, created_at, updated_at`

// List возвращает предметы по фильтру.
func (r *ItemRepository) List(ctx context.Context, f domain.ItemFilter) ([]domain.Item, error) {
	var (
		q    strings.Builder
		args []any
	)
	q.WriteString(`SELECT ` + itemColumns + ` FROM items WHERE 1 = 1`)

	if f.ID > 0 {
		args = append(args, f.ID)
		q.WriteString(fmt.Sprintf(" AND id = $%d", len(args)))
	}
	if f.Category != "" {
		args = append(args, string(f.Category))
		q.WriteString(fmt.Sprintf(" AND category = $%d", len(args)))
	}
	if term := strings.TrimSpace(f.Search); term != "" {
		args = append(args, "%"+escapeLike(term)+"%")
		q.WriteString(fmt.Sprintf(
			" AND (display_name ILIKE $%d ESCAPE '\\' OR market_hash_name ILIKE $%d ESCAPE '\\')",
			len(args), len(args),
		))
	}
	if f.OnlyBasket {
		q.WriteString(" AND in_basket")
	}
	if f.OnlyMonitored {
		q.WriteString(" AND monitored")
	}
	q.WriteString(" ORDER BY monitored DESC, in_basket DESC, weight DESC, display_name ASC")

	rows, err := r.db.QueryContext(ctx, q.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Item, 0, 32)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	return items, nil
}

// Get возвращает предмет по идентификатору.
func (r *ItemRepository) Get(ctx context.Context, id int64) (domain.Item, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM items WHERE id = $1`, id)
	item, err := scanItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Item{}, domain.ErrNotFound
	}
	return item, err
}

// GetByMarketHashName ищет предмет по точному market_hash_name.
func (r *ItemRepository) GetByMarketHashName(ctx context.Context, name string) (domain.Item, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+itemColumns+` FROM items WHERE market_hash_name = $1`, name)
	item, err := scanItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Item{}, domain.ErrNotFound
	}
	return item, err
}

// Create добавляет предмет в справочник.
func (r *ItemRepository) Create(ctx context.Context, item *domain.Item) error {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO items (market_hash_name, display_name, category, weight, in_basket, monitored, icon_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at`,
		item.MarketHashName, item.DisplayName, string(item.Category),
		item.Weight, item.InBasket, item.Monitored, item.IconURL,
	).Scan(&item.ID, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrDuplicate
		}
		return fmt.Errorf("create item: %w", err)
	}
	return nil
}

// Update сохраняет изменения предмета.
func (r *ItemRepository) Update(ctx context.Context, item *domain.Item) error {
	err := r.db.QueryRowContext(ctx, `
		UPDATE items
		SET market_hash_name = $2,
		    display_name     = $3,
		    category         = $4,
		    weight           = $5,
		    in_basket        = $6,
		    monitored        = $7,
		    icon_url         = $8,
		    updated_at       = NOW()
		WHERE id = $1
		RETURNING updated_at`,
		item.ID, item.MarketHashName, item.DisplayName, string(item.Category),
		item.Weight, item.InBasket, item.Monitored, item.IconURL,
	).Scan(&item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrDuplicate
		}
		return fmt.Errorf("update item: %w", err)
	}
	return nil
}

// Delete удаляет предмет вместе с его котировками (ON DELETE CASCADE).
func (r *ItemRepository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM items WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete item: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete item: %w", err)
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Count возвращает число предметов каталога.
func (r *ItemRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count items: %w", err)
	}
	return n, nil
}

// CountMonitored возвращает число предметов в списке наблюдения.
func (r *ItemRepository) CountMonitored(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE monitored`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count monitored items: %w", err)
	}
	return n, nil
}

type itemScanner interface {
	Scan(dest ...any) error
}

func scanItem(row itemScanner) (domain.Item, error) {
	var (
		item     domain.Item
		category string
	)
	err := row.Scan(
		&item.ID, &item.MarketHashName, &item.DisplayName, &category,
		&item.Weight, &item.InBasket, &item.Monitored, &item.IconURL,
		&item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return domain.Item{}, err
	}
	item.Category = domain.Category(category)
	return item, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}
