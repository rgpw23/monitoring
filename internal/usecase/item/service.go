// Package item содержит бизнес-логику управления справочником предметов.
package item

import (
	"context"
	"errors"
	"strings"

	"cs2economy/internal/domain"
)

// ValidationError — ошибка пользовательского ввода, пригодная для показа в UI.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func invalid(message string) error { return &ValidationError{Message: message} }

// CreateInput — данные формы добавления предмета.
type CreateInput struct {
	MarketHashName string
	DisplayName    string
	Category       domain.Category
	Weight         float64
	InBasket       bool
	Monitored      bool
}

// UpdateInput — данные формы редактирования предмета.
type UpdateInput struct {
	DisplayName string
	Category    domain.Category
	Weight      float64
	InBasket    bool
	Monitored   bool
}

// Service управляет отслеживаемыми предметами.
type Service struct {
	repo domain.ItemRepository
}

// NewService создаёт сервис предметов.
func NewService(repo domain.ItemRepository) *Service {
	return &Service{repo: repo}
}

// List возвращает предметы по фильтру.
func (s *Service) List(ctx context.Context, filter domain.ItemFilter) ([]domain.Item, error) {
	return s.repo.List(ctx, filter)
}

// Get возвращает предмет по идентификатору.
func (s *Service) Get(ctx context.Context, id int64) (domain.Item, error) {
	return s.repo.Get(ctx, id)
}

// Count возвращает число предметов каталога.
func (s *Service) Count(ctx context.Context) (int64, error) {
	return s.repo.Count(ctx)
}

// CountMonitored возвращает число отслеживаемых предметов.
func (s *Service) CountMonitored(ctx context.Context) (int64, error) {
	return s.repo.CountMonitored(ctx)
}

// Create добавляет предмет в систему мониторинга.
func (s *Service) Create(ctx context.Context, input CreateInput) (domain.Item, error) {
	item := domain.Item{
		MarketHashName: input.MarketHashName,
		DisplayName:    input.DisplayName,
		Category:       input.Category,
		Weight:         input.Weight,
		InBasket:       input.InBasket,
		Monitored:      input.Monitored,
	}
	item.Normalize()
	if !item.Category.Valid() {
		item.Category = domain.DetectCategory(item.MarketHashName)
	}
	if err := item.Validate(); err != nil {
		return domain.Item{}, invalid(err.Error())
	}
	if err := s.repo.Create(ctx, &item); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}

// Update изменяет отображаемое имя, категорию, вес и участие в корзине.
func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (domain.Item, error) {
	item, err := s.repo.Get(ctx, id)
	if err != nil {
		return domain.Item{}, err
	}
	item.DisplayName = strings.TrimSpace(input.DisplayName)
	item.Category = input.Category
	item.Weight = input.Weight
	item.InBasket = input.InBasket
	item.Monitored = input.Monitored
	item.Normalize()
	if !item.Category.Valid() {
		item.Category = domain.DetectCategory(item.MarketHashName)
	}
	if err := item.Validate(); err != nil {
		return domain.Item{}, invalid(err.Error())
	}
	if err := s.repo.Update(ctx, &item); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}

// SetMonitored добавляет предмет в список наблюдения или убирает из него.
// История котировок при этом сохраняется: предмет остаётся в каталоге.
func (s *Service) SetMonitored(ctx context.Context, id int64, monitored bool) (domain.Item, error) {
	item, err := s.repo.Get(ctx, id)
	if err != nil {
		return domain.Item{}, err
	}
	if item.Monitored == monitored {
		return item, nil
	}
	item.Monitored = monitored
	if err := s.repo.Update(ctx, &item); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}

// Delete убирает предмет из каталога вместе с его историей.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return invalid("предмет не найден")
		}
		return err
	}
	return nil
}
