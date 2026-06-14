// Package airquality is the library behind the airquality command line:
// the HTTP client, request shaping, and the typed data models for the
// Open-Meteo Air Quality API.
//
// The Client sets a real User-Agent, paces requests, and retries transient
// failures (429 and 5xx). All endpoint calls and JSON decoding build on top.
package airquality

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultUserAgent identifies the client to Open-Meteo.
const DefaultUserAgent = "airquality/dev (+https://github.com/tamnd/airquality-cli)"

// Host is the Open-Meteo Air Quality API host.
const Host = "air-quality-api.open-meteo.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// AirQuality holds one hour of air quality measurements at a location.
type AirQuality struct {
	Time            string  `kit:"id" json:"time"`
	PM10            float64 `json:"pm10"`
	PM25            float64 `json:"pm2_5"`
	CarbonMonoxide  float64 `json:"carbon_monoxide"`
	Ozone           float64 `json:"ozone"`
	SulphurDioxide  float64 `json:"sulphur_dioxide"`
	NitrogenDioxide float64 `json:"nitrogen_dioxide"`
	UVIndex         float64 `json:"uv_index"`
}

// wireResponse is the raw JSON shape returned by the Open-Meteo API.
type wireResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
	Hourly    struct {
		Time            []string  `json:"time"`
		PM10            []float64 `json:"pm10"`
		PM25            []float64 `json:"pm2_5"`
		CarbonMonoxide  []float64 `json:"carbon_monoxide"`
		Ozone           []float64 `json:"ozone"`
		SulphurDioxide  []float64 `json:"sulphur_dioxide"`
		NitrogenDioxide []float64 `json:"nitrogen_dioxide"`
		UVIndex         []float64 `json:"uv_index"`
	} `json:"hourly"`
}

// safeGet returns slice[i] if i is within bounds, otherwise 0.0.
func safeGet(s []float64, i int) float64 {
	if i < len(s) {
		return s[i]
	}
	return 0.0
}

// Client talks to the Open-Meteo Air Quality API over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 30s timeout, a 200ms
// minimum gap between requests, and five retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   5,
	}
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings. The body is read fully and closed here.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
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
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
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

// Forecast fetches hourly air quality for a lat/lon coordinate over the given
// number of forecast days (1-7). Results are truncated to limit records.
func (c *Client) Forecast(ctx context.Context, lat, lon float64, days, limit int) ([]AirQuality, error) {
	url := fmt.Sprintf(
		"%s/v1/air-quality?latitude=%g&longitude=%g&hourly=pm10,pm2_5,carbon_monoxide,ozone,sulphur_dioxide,nitrogen_dioxide,uv_index&forecast_days=%d",
		BaseURL, lat, lon, days,
	)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}

	var wire wireResponse
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	times := wire.Hourly.Time
	out := make([]AirQuality, 0, len(times))
	for i, t := range times {
		out = append(out, AirQuality{
			Time:            t,
			PM10:            safeGet(wire.Hourly.PM10, i),
			PM25:            safeGet(wire.Hourly.PM25, i),
			CarbonMonoxide:  safeGet(wire.Hourly.CarbonMonoxide, i),
			Ozone:           safeGet(wire.Hourly.Ozone, i),
			SulphurDioxide:  safeGet(wire.Hourly.SulphurDioxide, i),
			NitrogenDioxide: safeGet(wire.Hourly.NitrogenDioxide, i),
			UVIndex:         safeGet(wire.Hourly.UVIndex, i),
		})
	}

	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
