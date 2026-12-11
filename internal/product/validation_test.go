package product

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// A repository spy checks both what is persisted and that invalid input never
// starts repository work. HTTP auth/roles are covered separately by main_test.go.
type productSpy struct {
	calls      int
	lookupSKU  string
	saved      Product
	existing   Product
	duplicate  bool
	page, size int
	ctx        context.Context
}

func (r *productSpy) Create(ctx context.Context, p *Product) error {
	r.calls++
	r.ctx = ctx
	r.saved = *p
	return nil
}
func (r *productSpy) GetByID(ctx context.Context, id string) (*Product, error) {
	r.calls++
	r.ctx = ctx
	p := r.existing
	return &p, nil
}
func (r *productSpy) GetBySKU(ctx context.Context, sku string) (*Product, error) {
	r.calls++
	r.ctx = ctx
	r.lookupSKU = sku
	if r.duplicate {
		p := r.existing
		return &p, nil
	}
	return nil, ErrProductNotFound
}
func (r *productSpy) List(ctx context.Context, page, size int) ([]Product, int, error) {
	r.calls++
	r.ctx = ctx
	r.page = page
	r.size = size
	return []Product{}, 21, nil
}
func (r *productSpy) Update(ctx context.Context, p *Product) error {
	r.calls++
	r.ctx = ctx
	r.saved = *p
	return nil
}
func (r *productSpy) Delete(ctx context.Context, id string) error { r.calls++; return nil }
func stringPtr(s string) *string                                  { return &s }
func validCreate() CreateProductRequest {
	return CreateProductRequest{SKU: "ITEM-1", Name: "Keyboard", Category: "Office", PriceCents: 1500}
}
func assertValidation(t *testing.T, err error, field string) {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Field != field {
		t.Fatalf("want validation for %s, got %v", field, err)
	}
}

func TestCreateNormalizesBeforeLookupAndPersistence(t *testing.T) {
	r := &productSpy{}
	s := NewService(r)
	req := validCreate()
	req.SKU = " \tMiXeD-1\n"
	req.Name = "\u2003Mechanical Keyboard\u2003"
	req.Category = " Office "
	req.Description = stringPtr("  keep formatting\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p, err := s.CreateProduct(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if r.lookupSKU != "MiXeD-1" || p.SKU != "MiXeD-1" || r.saved.Name != "Mechanical Keyboard" || r.saved.Category != "Office" {
		t.Fatalf("normalization missing: %+v", r.saved)
	}
	if *r.saved.Description != "  keep formatting\n" {
		t.Fatal("description was changed")
	}
	if req.SKU != " \tMiXeD-1\n" {
		t.Fatal("caller request mutated")
	}
	if r.ctx != ctx {
		t.Fatal("request context not propagated")
	}
	r = &productSpy{duplicate: true}
	_, err = NewService(r).CreateProduct(ctx, req)
	if !errors.Is(err, ErrSKUAlreadyExists) || r.calls != 1 || r.lookupSKU != "MiXeD-1" {
		t.Fatalf("duplicate check must use normalized SKU: %v", err)
	}
}

func TestProductWriteHTTPRejectsWhitespace(t *testing.T) {
	for _, method := range []string{"POST", "PUT"} {
		t.Run(method, func(t *testing.T) {
			repo := &productSpy{}
			h := NewHandler(NewService(repo))
			router := chi.NewRouter()
			router.Post("/products", h.CreateProduct)
			router.Put("/products/{id}", h.UpdateProduct)
			path := "/products"
			body := `{"sku":"LEARN-1","name":"   ","category":"Office","price_cents":1500}`
			if method == "PUT" {
				path += "/existing-id"
				body = `{"name":"   "}`
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
			if w.Code != 400 || repo.calls != 0 || !strings.Contains(w.Body.String(), "name is required") {
				t.Fatalf("want HTTP validation before SQL: status=%d calls=%d body=%s", w.Code, repo.calls, w.Body.String())
			}
		})
	}
}

func TestCreateRejectsInvalidInputBeforeRepository(t *testing.T) {
	cases := []struct {
		name, field string
		change      func(*CreateProductRequest)
	}{
		{"blank sku", "sku", func(r *CreateProductRequest) { r.SKU = " \t\n" }},
		{"blank name", "name", func(r *CreateProductRequest) { r.Name = "\u2003 \n" }},
		{"blank category", "category", func(r *CreateProductRequest) { r.Category = " " }},
		{"zero price", "price_cents", func(r *CreateProductRequest) { r.PriceCents = 0 }},
		{"negative price", "price_cents", func(r *CreateProductRequest) { r.PriceCents = -1 }},
		{"long sku", "sku", func(r *CreateProductRequest) { r.SKU = strings.Repeat("界", 101) }},
		{"long name", "name", func(r *CreateProductRequest) { r.Name = strings.Repeat("界", 256) }},
		{"long category", "category", func(r *CreateProductRequest) { r.Category = strings.Repeat("界", 101) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &productSpy{}
			req := validCreate()
			tc.change(&req)
			_, err := NewService(repo).CreateProduct(context.Background(), req)
			assertValidation(t, err, tc.field)
			if repo.calls != 0 {
				t.Fatal("invalid input reached repository")
			}
		})
	}
}

func TestCharacterLimitsMatchVarcharCharacters(t *testing.T) {
	req := validCreate()
	req.SKU = " " + strings.Repeat("界", 100) + " "
	req.Name = strings.Repeat("界", 255)
	req.Category = strings.Repeat("界", 100)
	if _, err := NewService(&productSpy{}).CreateProduct(context.Background(), req); err != nil {
		t.Fatalf("valid Unicode character limits rejected: %v", err)
	}
}

func TestUpdateNormalizesWithoutChangingCallerPointers(t *testing.T) {
	name, category := " Keyboard Pro ", " Office "
	req := UpdateProductRequest{Name: &name, Category: &category}
	repo := &productSpy{existing: Product{ID: "id", SKU: "Original-SKU", Name: "Old", Category: "Old", PriceCents: 500}}
	p, err := NewService(repo).UpdateProduct(context.Background(), "id", req)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Keyboard Pro" || p.Category != "Office" || p.SKU != "Original-SKU" || p.PriceCents != 500 {
		t.Fatalf("unexpected partial update: %+v", p)
	}
	if name != " Keyboard Pro " || category != " Office " || req.SKU != nil {
		t.Fatal("caller input was mutated or omitted field was filled")
	}
	for _, tc := range []struct {
		field string
		req   UpdateProductRequest
	}{
		{"sku", UpdateProductRequest{SKU: stringPtr(" ")}},
		{"name", UpdateProductRequest{Name: stringPtr("\t")}},
		{"category", UpdateProductRequest{Category: stringPtr("\u2003")}},
	} {
		repo := &productSpy{}
		_, err := NewService(repo).UpdateProduct(context.Background(), "id", tc.req)
		assertValidation(t, err, tc.field)
		if repo.calls != 0 {
			t.Fatal("invalid update reached repository")
		}
	}
}

func TestPaginationHTTPContract(t *testing.T) {
	for _, tc := range []struct {
		query      string
		page, size int
	}{
		{"", 1, 20}, {"page=2&page_size=10", 2, 10}, {"page=1&page_size=100", 1, 100}, {"page=3", 3, 20},
	} {
		t.Run(tc.query, func(t *testing.T) {
			repo := &productSpy{}
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "/api/v1/products/?"+tc.query, nil)
			NewHandler(NewService(repo)).ListProducts(w, req)
			if w.Code != 200 || repo.calls != 1 || repo.page != tc.page || repo.size != tc.size {
				t.Fatalf("status=%d page=%d size=%d body=%s", w.Code, repo.page, repo.size, w.Body.String())
			}
		})
	}
	maxInt := strconv.Itoa(int(^uint(0) >> 1))
	for _, query := range []string{"page=abc", "page=0", "page=-1", "page=", "page=1.5", "page=1&page=2", "page_size=0", "page_size=101", "page_size=abc", "page_size=", "page_size=1&page_size=2", "page=" + maxInt + "0", "page=" + maxInt + "&page_size=100", "page=%zz"} {
		t.Run(query, func(t *testing.T) {
			repo := &productSpy{}
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "/api/v1/products/?"+query, nil)
			NewHandler(NewService(repo)).ListProducts(w, req)
			if w.Code != 400 || repo.calls != 0 {
				t.Fatalf("want 400 with no repository calls; got %d calls=%d body=%s", w.Code, repo.calls, w.Body.String())
			}
		})
	}
}

func TestDirectServiceAndRepositoryPaginationValidation(t *testing.T) {
	for _, pair := range [][2]int{{0, 20}, {1, 0}, {1, 101}, {int(^uint(0) >> 1), 100}} {
		repo := &productSpy{}
		_, err := NewService(repo).ListProducts(context.Background(), pair[0], pair[1])
		if err == nil || repo.calls != 0 {
			t.Fatalf("service accepted invalid pagination: %v", pair)
		}
		// No SQL DB is supplied: invalid direct calls must return before SQL work.
		_, _, err = NewMySQLRepository(nil).List(context.Background(), pair[0], pair[1])
		if err == nil {
			t.Fatal("repository accepted invalid pagination")
		}
	}
	response, err := NewService(&productSpy{}).ListProducts(context.Background(), 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if response.Meta.TotalPages != 2 {
		t.Fatal("incorrect total_pages")
	}
}
