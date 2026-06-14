package airquality

import (
	"context"
	"fmt"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes airquality as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/airquality-cli/airquality"
//
// The init below registers it; the host then dereferences airquality:// URIs
// by routing to the operations Register installs. The same Domain also builds
// the standalone airquality binary (see cli.NewApp), so the binary and a host
// share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the airquality driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "airquality",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "airquality",
			Short:  "A command line for Open-Meteo air quality data.",
			Long: `A command line for Open-Meteo air quality data.

airquality reads public air quality forecasts from air-quality-api.open-meteo.com
over plain HTTPS, shapes them into clean hourly records, and prints output that
pipes into the rest of your tools. No API key required.`,
			Site: Host,
			Repo: "https://github.com/tamnd/airquality-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "forecast",
		Group:   "read",
		List:    true,
		Summary: "Get hourly air quality forecast for a lat/lon location",
	}, forecastOp)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type forecastInput struct {
	Lat    float64 `kit:"flag" help:"latitude" default:"0"`
	Lon    float64 `kit:"flag" help:"longitude" default:"0"`
	Days   int     `kit:"flag" help:"forecast days (1-7)" default:"1"`
	Limit  int     `kit:"flag,inherit" help:"max hourly records" default:"24"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func forecastOp(ctx context.Context, in forecastInput, emit func(*AirQuality) error) error {
	records, err := in.Client.Forecast(ctx, in.Lat, in.Lon, in.Days, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range records {
		if err := emit(&records[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: URI-native string functions, pure and network-free ---

// Classify turns a lat,lon pattern or a full URL into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	var lat, lon float64
	if n, _ := fmt.Sscanf(input, "%f,%f", &lat, &lon); n == 2 {
		return "location", fmt.Sprintf("%g,%g", lat, lon), nil
	}
	if input != "" {
		return "query", input, nil
	}
	return "", "", errs.Usage("unrecognized airquality reference: %q", input)
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "location":
		var lat, lon float64
		if n, _ := fmt.Sscanf(id, "%f,%f", &lat, &lon); n == 2 {
			return fmt.Sprintf(
				"%s/v1/air-quality?latitude=%g&longitude=%g&hourly=pm10&forecast_days=1",
				BaseURL, lat, lon,
			), nil
		}
		return "", errs.Usage("location id must be lat,lon: %q", id)
	default:
		return "", errs.Usage("airquality has no resource type %q", uriType)
	}
}

// --- helpers ---

func mapErr(err error) error {
	return err
}
