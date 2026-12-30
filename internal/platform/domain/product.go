package domain

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	ProductStatusActive     = "active"
	ProductStatusBeta       = "beta"
	ProductStatusComingSoon = "coming_soon"
	ProductStatusInactive   = "inactive"
)

// Product represents a row in the products catalog table.
type Product struct {
	ID          string      `db:"id" json:"id"`
	Code        string      `db:"code" json:"code"`
	Slug        string      `db:"slug" json:"slug"`
	Name        string      `db:"name" json:"name"`
	Description string      `db:"description" json:"description"`
	Path        string      `db:"path" json:"path"`
	Status      string      `db:"status" json:"status"`
	IsHidden    bool        `db:"is_hidden" json:"is_hidden"`
	Aliases     ProductList `db:"aliases" json:"aliases"`
	SortOrder   int         `db:"sort_order" json:"sort_order"`
	CreatedAt   time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time   `db:"updated_at" json:"updated_at"`
}

// ProductListFilter represents server-side filter and pagination options for admin products.
type ProductListFilter struct {
	Page   int
	Limit  int
	Search string
	Status string
}

// ProductStats holds aggregate product counts across the full catalog.
type ProductStats struct {
	Total    int `db:"total" json:"total"`
	Visible  int `db:"visible" json:"visible"`
	Hidden   int `db:"hidden" json:"hidden"`
	Inactive int `db:"inactive" json:"inactive"`
}

// ProductListResponse represents a paginated admin product listing with summary stats.
type ProductListResponse struct {
	Items      []Product    `json:"items"`
	Total      int          `json:"total"`
	Page       int          `json:"page"`
	Limit      int          `json:"limit"`
	TotalPages int          `json:"total_pages"`
	Stats      ProductStats `json:"stats"`
}

// IsValidProductStatus checks whether s is one of the allowed product statuses.
func IsValidProductStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case ProductStatusActive, ProductStatusBeta, ProductStatusComingSoon, ProductStatusInactive:
		return true
	default:
		return false
	}
}

// NormalizeProductCode sanitizes a canonical product code (lowercase, trimmed).
func NormalizeProductCode(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// NormalizeProductPath ensures non-empty product paths start with a leading "/".
func NormalizeProductPath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

// ProductAliases returns deduplicated lowercase aliases including code and slug.
func ProductAliases(code, slug string, aliases []string) ProductList {
	seen := make(map[string]bool)
	out := make([]string, 0, len(aliases)+2)
	add := func(v string) {
		n := strings.ToLower(strings.TrimSpace(v))
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	add(code)
	add(slug)
	for _, a := range aliases {
		add(a)
	}
	return ProductList(out)
}

// Ensure ProductList implements sql.Scanner / driver.Valuer.
var (
	_ driver.Valuer = ProductList(nil)
)

// ProductRegistry caches product metadata (aliases, canonical order, titles)
// loaded from the products table so normalization stays fast and dynamic.
var (
	productRegistryMu    sync.RWMutex
	productAliasToCode   map[string]string
	productCanonicalList []string
	productNamesByCode   map[string]string
	productCodeToID      map[string]string
	productIDToCode      map[string]string
)

// SetRegisteredProducts refreshes the in-memory product normalization registry
// from the database rows (expected ordered by sort_order ASC, code ASC).
func SetRegisteredProducts(products []Product) {
	aliasMap := make(map[string]string, len(products)*3)
	orderList := make([]string, 0, len(products))
	nameMap := make(map[string]string, len(products))
	codeToID := make(map[string]string, len(products))
	idToCode := make(map[string]string, len(products))

	for _, p := range products {
		code := NormalizeProductCode(p.Code)
		if code == "" {
			code = NormalizeProductCode(p.Slug)
		}
		if code == "" {
			continue
		}
		code = strings.TrimPrefix(code, "koda-")
		orderList = append(orderList, code)
		if p.Name != "" {
			nameMap[code] = p.Name
		}
		if id := strings.ToLower(strings.TrimSpace(p.ID)); id != "" {
			codeToID[code] = id
			idToCode[id] = code
		}
		aliasMap[code] = code
		if slug := NormalizeProductCode(p.Slug); slug != "" {
			aliasMap[slug] = code
		}
		for _, a := range p.Aliases {
			if norm := NormalizeProductCode(a); norm != "" {
				aliasMap[norm] = code
			}
		}
	}

	productRegistryMu.Lock()
	productAliasToCode = aliasMap
	productCanonicalList = orderList
	productNamesByCode = nameMap
	productCodeToID = codeToID
	productIDToCode = idToCode
	productRegistryMu.Unlock()
}

// RegisteredProductIDByCode returns the UUID id for a product code (or alias) from public.products.
func RegisteredProductIDByCode(raw string) (string, bool) {
	code := NormalizeProductCode(raw)
	if code == "" {
		return "", false
	}
	productRegistryMu.RLock()
	defer productRegistryMu.RUnlock()
	if canonical, ok := productAliasToCode[code]; ok {
		code = canonical
	}
	id, ok := productCodeToID[code]
	return id, ok && id != ""
}

// RegisteredProductCodeByID returns the canonical product code for a product UUID from public.products.
func RegisteredProductCodeByID(id string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		return "", false
	}
	productRegistryMu.RLock()
	code, ok := productIDToCode[key]
	productRegistryMu.RUnlock()
	return code, ok && code != ""
}

// ResolveRegisteredProduct resolves raw against the dynamic product registry.
// Returns (canonicalCode, true) when matched.
func ResolveRegisteredProduct(raw string) (string, bool) {
	key := NormalizeProductCode(raw)
	if key == "" {
		return "", false
	}
	productRegistryMu.RLock()
	code, ok := productAliasToCode[key]
	productRegistryMu.RUnlock()
	if ok {
		return code, true
	}
	return "", false
}

// RegisteredProductOrder returns the canonical product ordering from the registry.
func RegisteredProductOrder() []string {
	productRegistryMu.RLock()
	defer productRegistryMu.RUnlock()
	if len(productCanonicalList) == 0 {
		return nil
	}
	out := make([]string, len(productCanonicalList))
	copy(out, productCanonicalList)
	return out
}

// RegisteredProductName returns the display name for code if present in the registry.
func RegisteredProductName(code string) (string, bool) {
	key := NormalizeProductCode(code)
	productRegistryMu.RLock()
	name, ok := productNamesByCode[key]
	productRegistryMu.RUnlock()
	return name, ok
}

// MarshalAliasesJSON marshals a slice of aliases to JSON bytes.
func MarshalAliasesJSON(aliases []string) ([]byte, error) {
	if len(aliases) == 0 {
		return []byte("[]"), nil
	}
	b, err := json.Marshal(aliases)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal product aliases: %w", err)
	}
	return b, nil
}
