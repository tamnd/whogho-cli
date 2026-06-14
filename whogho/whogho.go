// Package whogho is the library behind the whogho command line:
// the HTTP client, request shaping, and the typed data models for the
// WHO Global Health Observatory (GHO) OData API.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
// Build your endpoint calls and JSON decoding on top of it.
package whogho

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Host is the base hostname for the WHO GHO OData API.
const Host = "ghoapi.azureedge.net"

// Config holds all tuneable parameters for the Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns a Config with sensible production defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://ghoapi.azureedge.net/api",
		UserAgent: "whogho-cli/0.1.0 (github.com/tamnd/whogho-cli)",
		Rate:      300 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the WHO GHO OData API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// --- Data models ---

// Indicator is a WHO GHO indicator definition.
type Indicator struct {
	Code     string `json:"IndicatorCode"`
	Name     string `json:"IndicatorName"`
	URL      string `json:"IndicatorUrl,omitempty"`
	Language string `json:"Language,omitempty"`
}

// DataPoint is a single observation from the WHO GHO data.
type DataPoint struct {
	Indicator  string   `json:"indicator"`
	Country    string   `json:"country,omitempty"`    // SpatialDim
	Year       int      `json:"year,omitempty"`       // TimeDim
	Value      *float64 `json:"value"`                // NumericValue, nil if missing
	Low        *float64 `json:"low,omitempty"`
	High       *float64 `json:"high,omitempty"`
	Dimension1 string   `json:"dimension1,omitempty"` // Dim1 (e.g. SEX_BTSX)
	Comments   string   `json:"comments,omitempty"`
}

// Country is a WHO GHO country (spatial dimension) value.
type Country struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Region string `json:"region,omitempty"`
}

// --- OData envelope ---

type oDataEnvelope[T any] struct {
	Value []T `json:"value"`
}

// raw API shapes (field names match the OData response exactly)

type rawIndicator struct {
	IndicatorCode string `json:"IndicatorCode"`
	IndicatorName string `json:"IndicatorName"`
	IndicatorUrl  string `json:"IndicatorUrl"`
	Language      string `json:"Language"`
}

type rawDataPoint struct {
	IndicatorCode string   `json:"IndicatorCode"`
	SpatialDim    string   `json:"SpatialDim"`
	TimeDim       int      `json:"TimeDim"`
	NumericValue  *float64 `json:"NumericValue"`
	Low           *float64 `json:"Low"`
	High          *float64 `json:"High"`
	Dim1          string   `json:"Dim1"`
	Comments      string   `json:"Comments"`
}

type rawDimensionValue struct {
	Code        string `json:"Code"`
	Title       string `json:"Title"`
	ParentDim   string `json:"ParentDim"`
	ParentCode  string `json:"ParentCode"`
	ParentTitle string `json:"ParentTitle"`
}

// --- API methods ---

// Indicators lists all indicators, optionally filtered by name search and limited.
func (c *Client) Indicators(ctx context.Context, search string, limit int) ([]Indicator, error) {
	u := c.cfg.BaseURL + "/Indicator"
	params := url.Values{}
	if search != "" {
		params.Set("$filter", "contains(IndicatorName,'"+search+"')")
	}
	if limit > 0 {
		params.Set("$top", strconv.Itoa(limit))
	}
	if len(params) > 0 {
		u += "?" + params.Encode()
	}

	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}

	var env oDataEnvelope[rawIndicator]
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decode indicators: %w", err)
	}

	out := make([]Indicator, len(env.Value))
	for i, r := range env.Value {
		out[i] = Indicator{
			Code:     r.IndicatorCode,
			Name:     r.IndicatorName,
			URL:      r.IndicatorUrl,
			Language: r.Language,
		}
	}
	return out, nil
}

// GetData retrieves data points for a given indicator, optionally filtering by
// country code, year, Dim1 value, and limiting the number of results.
func (c *Client) GetData(ctx context.Context, indicatorCode, country string, year int, dim1 string, limit int) ([]DataPoint, error) {
	u := c.cfg.BaseURL + "/" + indicatorCode
	params := url.Values{}

	var filters []string
	if country != "" {
		filters = append(filters, "SpatialDim eq '"+country+"'")
	}
	if year > 0 {
		filters = append(filters, "TimeDim eq "+strconv.Itoa(year))
	}
	if dim1 != "" {
		filters = append(filters, "Dim1 eq '"+dim1+"'")
	}
	if len(filters) > 0 {
		f := filters[0]
		for _, extra := range filters[1:] {
			f += " and " + extra
		}
		params.Set("$filter", f)
	}
	if limit > 0 {
		params.Set("$top", strconv.Itoa(limit))
	}
	if len(params) > 0 {
		u += "?" + params.Encode()
	}

	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}

	var env oDataEnvelope[rawDataPoint]
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decode data for %s: %w", indicatorCode, err)
	}

	out := make([]DataPoint, len(env.Value))
	for i, r := range env.Value {
		out[i] = DataPoint{
			Indicator:  r.IndicatorCode,
			Country:    r.SpatialDim,
			Year:       r.TimeDim,
			Value:      r.NumericValue,
			Low:        r.Low,
			High:       r.High,
			Dimension1: r.Dim1,
			Comments:   r.Comments,
		}
	}
	return out, nil
}

// Countries lists all WHO GHO country dimension values.
func (c *Client) Countries(ctx context.Context, limit int) ([]Country, error) {
	u := c.cfg.BaseURL + "/DIMENSION/COUNTRY/DimensionValues"
	if limit > 0 {
		u += "?$top=" + strconv.Itoa(limit)
	}

	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}

	var env oDataEnvelope[rawDimensionValue]
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decode countries: %w", err)
	}

	out := make([]Country, len(env.Value))
	for i, r := range env.Value {
		out[i] = Country{
			Code:   r.Code,
			Name:   r.Title,
			Region: r.ParentTitle,
		}
	}
	return out, nil
}

// --- HTTP layer ---

// get fetches rawURL, pacing and retrying according to the client's config.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
