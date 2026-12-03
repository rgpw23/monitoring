package httpdelivery

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"cs2economy/internal/domain"
	"cs2economy/internal/usecase/analytics"
	"cs2economy/internal/usecase/collector"
	"cs2economy/internal/usecase/item"
)

// Common — поля, общие для всех HTML-страниц.
type Common struct {
	Title     string
	Subtitle  string
	Active    string
	CSRFToken string
	OK        string
	Err       string
	Year      int
}

// DashboardPage — данные главной страницы.
type DashboardPage struct {
	Common
	Dashboard analytics.Dashboard
}

// CatalogPage — данные страниц «Рынок» и «Мониторинг».
type CatalogPage struct {
	Common
	Items          []domain.ItemQuote
	Filter         domain.ItemFilter
	Categories     []domain.Category
	TotalCount     int
	FoundCount     int
	MonitoredCount int
}

// ItemPage — данные страницы предмета.
type ItemPage struct {
	Common
	Detail analytics.ItemDetail
}

// MethodologyPage — данные справочной страницы.
type MethodologyPage struct {
	Common
	Dashboard      analytics.Dashboard
	BasketItems    []domain.Item
	AllItems       int
	MonitoredItems int
}

// ErrorPage — страница ошибки.
type ErrorPage struct {
	Common
	Code    int
	Message string
}

// Handler объединяет HTTP-обработчики и зависимости приложения.
type Handler struct {
	renderer  *Renderer
	items     *item.Service
	analytics *analytics.Service
	collector *collector.Service
	db        *sql.DB
	logger    *slog.Logger
}

// NewHandler создаёт HTTP-слой.
func NewHandler(
	renderer *Renderer,
	items *item.Service,
	analyticsService *analytics.Service,
	collectorService *collector.Service,
	db *sql.DB,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		renderer:  renderer,
		items:     items,
		analytics: analyticsService,
		collector: collectorService,
		db:        db,
		logger:    logger,
	}
}

// Routes собирает роутер и middleware.
func (h *Handler) Routes(static fs.FS) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", h.dashboard)
	mux.HandleFunc("GET /market", h.market)
	mux.HandleFunc("GET /monitoring", h.monitoring)
	mux.HandleFunc("GET /catalog", h.catalogRedirect)
	mux.HandleFunc("GET /items/{id}", h.itemDetail)
	mux.HandleFunc("GET /methodology", h.methodology)

	mux.HandleFunc("POST /items", h.createItem)
	mux.HandleFunc("POST /items/{id}", h.updateItem)
	mux.HandleFunc("POST /items/{id}/delete", h.deleteItem)
	mux.HandleFunc("POST /items/{id}/monitor", h.toggleMonitor)
	mux.HandleFunc("POST /admin/collect", h.collect)

	mux.HandleFunc("GET /api/dashboard", h.apiDashboard)
	mux.HandleFunc("GET /api/items", h.apiItems)
	mux.HandleFunc("GET /api/items/{id}/history", h.apiItemHistory)
	mux.HandleFunc("GET /healthz", h.health)

	fileServer := http.FileServerFS(static)
	mux.Handle("GET /static/", http.StripPrefix("/static/", fileServer))

	var handler http.Handler = mux
	handler = withCSRF(handler)
	handler = securityHeaders(handler)
	handler = withLogging(h.logger, handler)
	handler = withRecovery(h.logger, handler)
	return handler
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		h.notFound(w, r)
		return
	}
	data, err := h.analytics.Dashboard(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	h.render(w, r, "dashboard.html", DashboardPage{
		Common:    h.common(r, "Дашборд", "Инфляция и покупательная способность Steam USD", "dashboard"),
		Dashboard: data,
	})
}

func (h *Handler) market(w http.ResponseWriter, r *http.Request) {
	filter := itemFilterFromQuery(r)
	quotes, err := h.analytics.Catalog(r.Context(), filter)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	monitored, err := h.items.CountMonitored(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	all, err := h.items.Count(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	h.render(w, r, "market.html", CatalogPage{
		Common:         h.common(r, "Рынок CS2", "Статистика по всем предметам каталога", "market"),
		Items:          quotes,
		Filter:         filter,
		Categories:     domain.AllCategories,
		TotalCount:     int(all),
		FoundCount:     len(quotes),
		MonitoredCount: int(monitored),
	})
}

func (h *Handler) monitoring(w http.ResponseWriter, r *http.Request) {
	filter := itemFilterFromQuery(r)
	filter.OnlyMonitored = true
	quotes, err := h.analytics.Catalog(r.Context(), filter)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	all, err := h.items.Count(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	monitored, err := h.items.CountMonitored(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	h.render(w, r, "monitoring.html", CatalogPage{
		Common:         h.common(r, "Мониторинг", "Предметы, которые вы отслеживаете", "monitoring"),
		Items:          quotes,
		Filter:         filter,
		Categories:     domain.AllCategories,
		TotalCount:     int(all),
		FoundCount:     len(quotes),
		MonitoredCount: int(monitored),
	})
}

// catalogRedirect сохраняет старые ссылки на каталог.
func (h *Handler) catalogRedirect(w http.ResponseWriter, r *http.Request) {
	target := "/market"
	if query := r.URL.RawQuery; query != "" {
		target += "?" + query
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func itemFilterFromQuery(r *http.Request) domain.ItemFilter {
	filter := domain.ItemFilter{
		Category: domain.Category(strings.TrimSpace(r.URL.Query().Get("category"))),
		Search:   strings.TrimSpace(r.URL.Query().Get("q")),
	}
	if !filter.Category.Valid() {
		filter.Category = ""
	}
	return filter
}

func (h *Handler) itemDetail(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.notFound(w, r)
		return
	}
	detail, err := h.analytics.ItemDetail(r.Context(), id)
	if errors.Is(err, domain.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	h.render(w, r, "item.html", ItemPage{
		Common: h.common(r, detail.Item.DisplayName, "Детальная аналитика предмета", "market"),
		Detail: detail,
	})
}

func (h *Handler) methodology(w http.ResponseWriter, r *http.Request) {
	items, err := h.items.List(r.Context(), domain.ItemFilter{})
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	basket := make([]domain.Item, 0, len(items))
	monitored := 0
	for _, entry := range items {
		if entry.Monitored {
			monitored++
		}
		if entry.InBasket {
			basket = append(basket, entry)
		}
	}
	sort.Slice(basket, func(i, j int) bool { return basket[i].Weight > basket[j].Weight })

	dashboard, err := h.analytics.Dashboard(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}

	h.render(w, r, "methodology.html", MethodologyPage{
		Common:         h.common(r, "Методика расчёта", "Формулы, корзина и источники данных", "methodology"),
		Dashboard:      dashboard,
		BasketItems:    basket,
		AllItems:       len(items),
		MonitoredItems: monitored,
	})
}

func (h *Handler) createItem(w http.ResponseWriter, r *http.Request) {
	weight, err := parseWeight(r.FormValue("weight"))
	if err != nil {
		redirectMessage(w, r, "/monitoring", "err", err.Error())
		return
	}
	input := item.CreateInput{
		MarketHashName: r.FormValue("market_hash_name"),
		DisplayName:    r.FormValue("display_name"),
		Category:       domain.Category(r.FormValue("category")),
		Weight:         weight,
		InBasket:       r.FormValue("in_basket") != "",
		Monitored:      true,
	}
	created, err := h.items.Create(r.Context(), input)
	if err != nil {
		h.formError(w, r, err, "/monitoring")
		return
	}

	// Не ждём часового цикла: сразу запрашиваем котировки нового предмета,
	// чтобы на его странице были цены и графики.
	message := "Предмет добавлен в мониторинг"
	collectCtx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	if result, err := h.collector.CollectItem(collectCtx, created.ID); err != nil {
		h.logger.Warn("initial item collection failed", "item_id", created.ID, "error", err)
		message += ". Цены появятся после следующего сбора котировок"
	} else if result.Saved > 0 {
		message += ", котировки загружены"
	}
	redirectMessage(w, r, fmt.Sprintf("/items/%d", created.ID), "ok", message)
}

func (h *Handler) updateItem(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.notFound(w, r)
		return
	}
	weight, err := parseWeight(r.FormValue("weight"))
	if err != nil {
		redirectMessage(w, r, "/monitoring", "err", err.Error())
		return
	}
	input := item.UpdateInput{
		DisplayName: r.FormValue("display_name"),
		Category:    domain.Category(r.FormValue("category")),
		Weight:      weight,
		InBasket:    r.FormValue("in_basket") != "",
		Monitored:   r.FormValue("monitored") != "",
	}
	updated, err := h.items.Update(r.Context(), id, input)
	if err != nil {
		h.formError(w, r, err, "/monitoring")
		return
	}
	redirectMessage(w, r, fmt.Sprintf("/items/%d", updated.ID), "ok", "Изменения сохранены")
}

// toggleMonitor добавляет предмет из каталога в мониторинг или убирает его.
func (h *Handler) toggleMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.notFound(w, r)
		return
	}
	monitored := r.FormValue("monitored") == "1"
	updated, err := h.items.SetMonitored(r.Context(), id, monitored)
	if err != nil {
		h.formError(w, r, err, "/market")
		return
	}
	target := safeBackTarget(r.FormValue("back"), "/market")
	message := "Предмет убран из мониторинга"
	if monitored {
		message = "Предмет добавлен в мониторинг"
	}
	if updated.Monitored != monitored {
		message = "Статус мониторинга не изменился"
	}
	redirectMessage(w, r, target, "ok", message)
}

func safeBackTarget(raw, fallback string) string {
	switch raw {
	case "/", "/market", "/monitoring":
		return raw
	default:
		return fallback
	}
}

func (h *Handler) deleteItem(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		h.notFound(w, r)
		return
	}
	if err := h.items.Delete(r.Context(), id); err != nil {
		h.formError(w, r, err, "/monitoring")
		return
	}
	redirectMessage(w, r, "/monitoring", "ok", "Предмет удалён из каталога вместе с историей")
}

func (h *Handler) collect(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()

	back := safeBackTarget(r.FormValue("back"), "/")
	result, err := h.collector.CollectOnce(ctx)
	if err != nil {
		switch {
		case errors.Is(err, collector.ErrBusy):
			redirectMessage(w, r, back, "err", "Сбор котировок уже выполняется")
		case errors.Is(err, collector.ErrNoQuotes):
			redirectMessage(w, r, back, "err", "Не удалось получить котировки: проверьте доступ к API")
		default:
			h.logger.Error("manual collection failed", "error", err)
			redirectMessage(w, r, back, "err", "Ошибка сбора котировок: "+err.Error())
		}
		return
	}

	message := fmt.Sprintf("Сохранено котировок: %d · Steam: %d · CSFloat: %d",
		result.Saved, result.SteamOK, result.CSFloatOK)
	if len(result.Errors) > 0 {
		message += fmt.Sprintf(" · ошибок: %d", len(result.Errors))
	}
	redirectMessage(w, r, back, "ok", message)
}

func (h *Handler) apiDashboard(w http.ResponseWriter, r *http.Request) {
	data, err := h.analytics.Dashboard(r.Context())
	if err != nil {
		h.logger.Error("api dashboard failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, data)
}

type apiItemDTO struct {
	ID             int64           `json:"id"`
	MarketHashName string          `json:"marketHashName"`
	DisplayName    string          `json:"displayName"`
	Category       domain.Category `json:"category"`
	CategoryLabel  string          `json:"categoryLabel"`
	Weight         float64         `json:"weight"`
	InBasket       bool            `json:"inBasket"`
	Monitored      bool            `json:"monitored"`
	SteamUSD       *float64        `json:"steamUsd"`
	CSFloatUSD     *float64        `json:"csfloatUsd"`
	SpreadPct      *float64        `json:"spreadPct"`
	Change24h      *float64        `json:"change24h"`
	SteamVolume    int64           `json:"steamVolume"`
	CSFloatVolume  int64           `json:"csfloatVolume"`
	UpdatedAt      *time.Time      `json:"updatedAt,omitempty"`
}

func (h *Handler) apiItems(w http.ResponseWriter, r *http.Request) {
	filter := itemFilterFromQuery(r)
	filter.OnlyBasket = r.URL.Query().Get("basket") == "1"
	filter.OnlyMonitored = r.URL.Query().Get("monitored") == "1"
	quotes, err := h.analytics.Catalog(r.Context(), filter)
	if err != nil {
		h.logger.Error("api items failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	items := make([]apiItemDTO, 0, len(quotes))
	for _, quote := range quotes {
		dto := apiItemDTO{
			ID:             quote.Item.ID,
			MarketHashName: quote.Item.MarketHashName,
			DisplayName:    quote.Item.DisplayName,
			Category:       quote.Item.Category,
			CategoryLabel:  quote.Item.Category.Label(),
			Weight:         quote.Item.Weight,
			InBasket:       quote.Item.InBasket,
			Monitored:      quote.Item.Monitored,
		}
		if quote.Steam != nil {
			value := quote.Steam.PriceUSD()
			dto.SteamUSD = &value
			dto.SteamVolume = quote.Steam.Volume
			updated := quote.Steam.CapturedAt
			dto.UpdatedAt = &updated
		}
		if quote.CSFloat != nil {
			value := quote.CSFloat.PriceUSD()
			dto.CSFloatUSD = &value
			dto.CSFloatVolume = quote.CSFloat.Volume
			updated := quote.CSFloat.CapturedAt
			dto.UpdatedAt = &updated
		}
		if spread, ok := quote.SpreadPct(); ok {
			dto.SpreadPct = &spread
		}
		if change, ok := quote.SteamChangePct(); ok {
			dto.Change24h = &change
		}
		items = append(items, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (h *Handler) apiItemHistory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 || parsed > 365 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid days"})
			return
		}
		days = parsed
	}
	series, err := h.analytics.ItemSeries(r.Context(), id, days)
	if errors.Is(err, domain.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "item not found"})
		return
	}
	if err != nil {
		h.logger.Error("api item history failed", "error", err, "item_id", id)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, series)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	status := http.StatusOK
	payload := map[string]any{
		"status": "ok",
		"time":   time.Now().UTC(),
	}
	if err := h.db.PingContext(ctx); err != nil {
		status = http.StatusServiceUnavailable
		payload["status"] = "degraded"
		payload["database"] = "down"
	} else {
		payload["database"] = "up"
	}
	writeJSON(w, status, payload)
}

func (h *Handler) common(r *http.Request, title, subtitle, active string) Common {
	return Common{
		Title:     title,
		Subtitle:  subtitle,
		Active:    active,
		CSRFToken: csrfTokenFrom(r.Context()),
		OK:        flashMessage(r.URL.Query().Get("ok")),
		Err:       flashMessage(r.URL.Query().Get("err")),
		Year:      time.Now().Year(),
	}
}

func flashMessage(value string) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > 300 {
		value = string(runes[:300]) + "…"
	}
	return value
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, page string, data any) {
	if err := h.renderer.Render(w, page, data); err != nil {
		h.logger.Error("render failed", "page", page, "error", err)
		http.Error(w, "Ошибка рендеринга страницы", http.StatusInternalServerError)
	}
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	h.render(w, r, "error.html", ErrorPage{
		Common:  h.common(r, "Страница не найдена", "Проверьте адрес", ""),
		Code:    http.StatusNotFound,
		Message: "Запрошенная страница или предмет не найдены.",
	})
}

func (h *Handler) serverError(w http.ResponseWriter, r *http.Request, err error) {
	h.logger.Error("handler error", "path", r.URL.Path, "error", err)
	w.WriteHeader(http.StatusInternalServerError)
	h.render(w, r, "error.html", ErrorPage{
		Common:  h.common(r, "Внутренняя ошибка", "Попробуйте обновить страницу", ""),
		Code:    http.StatusInternalServerError,
		Message: "Сервер не смог обработать запрос. Подробности записаны в журнал.",
	})
}

func (h *Handler) formError(w http.ResponseWriter, r *http.Request, err error, fallback string) {
	var validation *item.ValidationError
	switch {
	case errors.As(err, &validation):
		redirectMessage(w, r, fallback, "err", validation.Message)
	case errors.Is(err, domain.ErrDuplicate):
		redirectMessage(w, r, fallback, "err", "Предмет с таким market_hash_name уже отслеживается")
	case errors.Is(err, domain.ErrNotFound):
		redirectMessage(w, r, fallback, "err", "Предмет не найден")
	default:
		h.logger.Error("form processing failed", "error", err)
		redirectMessage(w, r, fallback, "err", "Не удалось сохранить изменения")
	}
}

func redirectMessage(w http.ResponseWriter, r *http.Request, path, key, message string) {
	values := url.Values{}
	values.Set(key, message)
	target := path + "?" + values.Encode()
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func pathID(r *http.Request) (int64, error) {
	raw := r.PathValue("id")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func parseWeight(raw string) (float64, error) {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), ",", ".")
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, errors.New("вес должен быть числом")
	}
	if value < 0 || value > 1 {
		return 0, errors.New("вес должен быть в диапазоне 0–1")
	}
	return value, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		// Ответ уже начал отправляться — остаётся только записать в лог.
		_ = err
	}
}
