package httpdelivery

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cs2economy/internal/domain"
)

// Renderer кэширует по одному набору шаблонов на страницу.
type Renderer struct {
	pages map[string]*template.Template
}

var pageTemplates = []string{
	"dashboard.html",
	"market.html",
	"monitoring.html",
	"item.html",
	"methodology.html",
	"error.html",
}

// NewRenderer парсит layout, общие partials и каждую страницу отдельно.
func NewRenderer(fsys fs.FS) (*Renderer, error) {
	renderer := &Renderer{pages: make(map[string]*template.Template, len(pageTemplates))}
	for _, page := range pageTemplates {
		tmpl, err := template.New("layout.html").Funcs(templateFuncs()).ParseFS(
			fsys,
			"templates/layout.html",
			"templates/partials.html",
			"templates/"+page,
		)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", page, err)
		}
		renderer.pages[page] = tmpl
	}
	return renderer, nil
}

// Render отрисовывает страницу целиком в буфер, чтобы не отдавать
// клиенту «половину» HTML при ошибке шаблона.
func (r *Renderer) Render(w http.ResponseWriter, page string, data any) error {
	tmpl, ok := r.pages[page]
	if !ok {
		return fmt.Errorf("unknown page %q", page)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout.html", data); err != nil {
		return fmt.Errorf("render %s: %w", page, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err := buf.WriteTo(w)
	return err
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"money":        moneyCents,
		"moneyPtr":     moneyCentsPtr,
		"usd":          func(v float64) string { return formatUSD(v, 2) },
		"usd4":         func(v float64) string { return formatUSD(v, 4) },
		"pct":          formatPercent,
		"plainPct":     func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) + "%" },
		"weightPct":    formatWeight,
		"ratio":        func(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) },
		"decimal":      func(v float64, digits int) string { return strconv.FormatFloat(v, 'f', digits, 64) },
		"date":         formatDate,
		"datetime":     formatDateTime,
		"ago":          humanAgo,
		"changeClass":  changeClass,
		"classPtr":     changeClassPtr,
		"pctPtr":       formatPercentPtr,
		"spreadOf":     spreadOf,
		"steamChange":  steamChangeOf,
		"cashChange":   cashChangeOf,
		"rateSpread":   func(v float64) float64 { return (v - 1) * 100 },
		"categoryCode": categoryCode,
		"json":         toJSON,
	}
}

func moneyCents(cents int64) string {
	return formatUSD(float64(cents)/100, 2)
}

func moneyCentsPtr(cents *int64) string {
	if cents == nil {
		return "—"
	}
	return moneyCents(*cents)
}

func formatUSD(value float64, decimals int) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	raw := strconv.FormatFloat(value, 'f', decimals, 64)
	intPart, frac, hasFrac := strings.Cut(raw, ".")
	grouped := groupThousands(intPart)
	if hasFrac {
		return sign + "$" + grouped + "." + frac
	}
	return sign + "$" + grouped
}

func groupThousands(digits string) string {
	var builder strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			builder.WriteByte(',')
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func formatPercent(value float64) string {
	if value > 0 {
		return "+" + strconv.FormatFloat(value, 'f', 2, 64) + "%"
	}
	return strconv.FormatFloat(value, 'f', 2, 64) + "%"
}

func formatWeight(weight float64) string {
	percent := weight * 100
	if percent >= 10 || percent == 0 {
		return strconv.FormatFloat(percent, 'f', 0, 64) + "%"
	}
	return strconv.FormatFloat(percent, 'f', 1, 64) + "%"
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("02.01.2006")
}

func formatDateTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("02.01.2006 15:04")
}

func humanAgo(t time.Time) string {
	if t.IsZero() {
		return "нет данных"
	}
	delta := time.Since(t)
	switch {
	case delta < time.Minute:
		return "только что"
	case delta < time.Hour:
		return fmt.Sprintf("%d мин назад", int(delta.Minutes()))
	case delta < 24*time.Hour:
		return fmt.Sprintf("%d ч назад", int(delta.Hours()))
	default:
		return fmt.Sprintf("%d дн назад", int(delta.Hours()/24))
	}
}

func changeClass(value float64) string {
	switch {
	case value > 0:
		return "is-up"
	case value < 0:
		return "is-down"
	default:
		return "is-flat"
	}
}

func changeClassPtr(value *float64) string {
	if value == nil {
		return "is-flat"
	}
	return changeClass(*value)
}

func formatPercentPtr(value *float64) string {
	if value == nil {
		return "—"
	}
	return formatPercent(*value)
}

func spreadOf(quote domain.ItemQuote) *float64 {
	value, ok := quote.SpreadPct()
	if !ok {
		return nil
	}
	return &value
}

func steamChangeOf(quote domain.ItemQuote) *float64 {
	value, ok := quote.SteamChangePct()
	if !ok {
		return nil
	}
	return &value
}

func cashChangeOf(quote domain.ItemQuote) *float64 {
	value, ok := quote.CSFloatChangePct()
	if !ok {
		return nil
	}
	return &value
}

func categoryCode(category domain.Category) string {
	switch category {
	case domain.CategoryCase:
		return "CS"
	case domain.CategoryWeapon:
		return "WP"
	case domain.CategoryCapsule:
		return "CP"
	case domain.CategoryKnife:
		return "KN"
	default:
		return "??"
	}
}

func toJSON(value any) template.JS {
	encoded, err := json.Marshal(value)
	if err != nil {
		return template.JS("null")
	}
	return template.JS(encoded)
}
