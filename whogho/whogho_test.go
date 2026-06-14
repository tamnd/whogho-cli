package whogho_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/whogho-cli/whogho"
)

// newTestClient returns a Client pointed at ts with no pacing.
func newTestClient(ts *httptest.Server) *whogho.Client {
	cfg := whogho.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return whogho.NewClient(cfg)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// TestIndicatorsList checks that Indicators() with no filter returns all items.
func TestIndicatorsList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Indicator" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, map[string]any{
			"value": []map[string]any{
				{"IndicatorCode": "WHOSIS_000001", "IndicatorName": "Life expectancy at birth (years)"},
				{"IndicatorCode": "WHOSIS_000015", "IndicatorName": "Healthy life expectancy (HALE) at birth (years)"},
			},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv)
	inds, err := c.Indicators(context.Background(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(inds) != 2 {
		t.Fatalf("got %d indicators, want 2", len(inds))
	}
	if inds[0].Code != "WHOSIS_000001" {
		t.Errorf("inds[0].Code = %q, want WHOSIS_000001", inds[0].Code)
	}
	if inds[1].Name != "Healthy life expectancy (HALE) at birth (years)" {
		t.Errorf("inds[1].Name = %q", inds[1].Name)
	}
}

// TestIndicatorsSearch checks that the $filter query parameter is sent correctly.
func TestIndicatorsSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Indicator" {
			http.NotFound(w, r)
			return
		}
		filter := r.URL.Query().Get("$filter")
		if filter == "" {
			http.Error(w, "missing $filter", http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{
			"value": []map[string]any{
				{"IndicatorCode": "WHOSIS_000001", "IndicatorName": "Life expectancy at birth (years)"},
			},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv)
	inds, err := c.Indicators(context.Background(), "life expectancy", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(inds) != 1 {
		t.Fatalf("got %d indicators, want 1", len(inds))
	}
	if inds[0].Code != "WHOSIS_000001" {
		t.Errorf("code = %q, want WHOSIS_000001", inds[0].Code)
	}
}

// TestGetData checks basic data retrieval for an indicator.
func TestGetData(t *testing.T) {
	val1 := 79.5
	val2 := 74.4

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/WHOSIS_000001" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, map[string]any{
			"value": []map[string]any{
				{
					"IndicatorCode": "WHOSIS_000001",
					"SpatialDim":    "USA",
					"TimeDim":       2020,
					"NumericValue":  val1,
					"Dim1":          "SEX_FMLE",
				},
				{
					"IndicatorCode": "WHOSIS_000001",
					"SpatialDim":    "USA",
					"TimeDim":       2020,
					"NumericValue":  val2,
					"Dim1":          "SEX_MLE",
				},
			},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv)
	pts, err := c.GetData(context.Background(), "WHOSIS_000001", "", 0, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 2 {
		t.Fatalf("got %d data points, want 2", len(pts))
	}
	if pts[0].Country != "USA" {
		t.Errorf("pts[0].Country = %q, want USA", pts[0].Country)
	}
	if pts[0].Year != 2020 {
		t.Errorf("pts[0].Year = %d, want 2020", pts[0].Year)
	}
	if pts[0].Value == nil || *pts[0].Value != val1 {
		t.Errorf("pts[0].Value = %v, want %v", pts[0].Value, val1)
	}
	if pts[1].Dimension1 != "SEX_MLE" {
		t.Errorf("pts[1].Dimension1 = %q, want SEX_MLE", pts[1].Dimension1)
	}
}

// TestGetDataWithFilters checks that country + year filters are applied.
func TestGetDataWithFilters(t *testing.T) {
	val := 79.5

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/WHOSIS_000001" {
			http.NotFound(w, r)
			return
		}
		filter := r.URL.Query().Get("$filter")
		if filter == "" {
			http.Error(w, "missing $filter", http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{
			"value": []map[string]any{
				{
					"IndicatorCode": "WHOSIS_000001",
					"SpatialDim":    "USA",
					"TimeDim":       2020,
					"NumericValue":  val,
					"Dim1":          "SEX_FMLE",
				},
			},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv)
	pts, err := c.GetData(context.Background(), "WHOSIS_000001", "USA", 2020, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 1 {
		t.Fatalf("got %d data points, want 1", len(pts))
	}
	if *pts[0].Value != val {
		t.Errorf("value = %v, want %v", *pts[0].Value, val)
	}
}

// TestCountriesList checks that Countries() returns properly mapped Country records.
func TestCountriesList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/DIMENSION/COUNTRY/DimensionValues" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, map[string]any{
			"value": []map[string]any{
				{"Code": "USA", "Title": "United States of America", "ParentTitle": "Americas"},
				{"Code": "FRA", "Title": "France", "ParentTitle": "Europe"},
				{"Code": "JPN", "Title": "Japan", "ParentTitle": "Western Pacific"},
			},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv)
	countries, err := c.Countries(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(countries) != 3 {
		t.Fatalf("got %d countries, want 3", len(countries))
	}
	if countries[0].Code != "USA" {
		t.Errorf("countries[0].Code = %q, want USA", countries[0].Code)
	}
	if countries[0].Name != "United States of America" {
		t.Errorf("countries[0].Name = %q", countries[0].Name)
	}
	if countries[0].Region != "Americas" {
		t.Errorf("countries[0].Region = %q, want Americas", countries[0].Region)
	}
	if countries[2].Code != "JPN" {
		t.Errorf("countries[2].Code = %q, want JPN", countries[2].Code)
	}
}

// TestGetDataNilValue checks that missing NumericValue is represented as nil.
func TestGetDataNilValue(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"value": []map[string]any{
				{
					"IndicatorCode": "SOMEIND",
					"SpatialDim":    "AFG",
					"TimeDim":       2000,
					"NumericValue":  nil,
					"Comments":      "data not available",
				},
			},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv)
	pts, err := c.GetData(context.Background(), "SOMEIND", "", 0, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 1 {
		t.Fatalf("got %d data points, want 1", len(pts))
	}
	if pts[0].Value != nil {
		t.Errorf("Value = %v, want nil", pts[0].Value)
	}
	if pts[0].Comments != "data not available" {
		t.Errorf("Comments = %q", pts[0].Comments)
	}
}
