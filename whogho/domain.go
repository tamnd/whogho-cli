package whogho

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes whogho as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/whogho-cli/whogho"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// whogho:// URIs by routing to the operations Register installs.
func init() { kit.Register(Domain{}) }

// Domain is the whogho driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "whogho",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "whogho",
			Short:  "A CLI for the WHO Global Health Observatory (GHO) OData API.",
			Long: `A CLI for the WHO Global Health Observatory (GHO) OData API.

whogho reads public WHO Global Health Observatory data over plain HTTPS, shapes
it into clean records, and prints output that pipes into the rest of your tools.
No API key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/whogho-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// indicators: list or search WHO GHO indicators
	kit.Handle(app, kit.OpMeta{Name: "indicators", Group: "read", List: true,
		Summary: "List or search WHO GHO indicators",
		URIType: "indicator"},
		listIndicators)

	// data: get data points for an indicator
	kit.Handle(app, kit.OpMeta{Name: "data", Group: "read", List: true,
		Summary: "Get data points for a WHO GHO indicator",
		URIType: "datapoint",
		Args:    []kit.Arg{{Name: "indicator", Help: "indicator code (e.g. WHOSIS_000001)"}}},
		listData)

	// countries: list all country codes and names
	kit.Handle(app, kit.OpMeta{Name: "countries", Group: "read", List: true,
		Summary: "List WHO GHO country codes and names",
		URIType: "country"},
		listCountries)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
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
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- inputs ---

type indicatorsInput struct {
	Search string  `kit:"flag" help:"search indicators by name"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type dataInput struct {
	Indicator string  `kit:"arg" help:"indicator code (e.g. WHOSIS_000001)"`
	Country   string  `kit:"flag" help:"country code filter (e.g. USA)"`
	Year      int     `kit:"flag" help:"year filter (e.g. 2020)"`
	Dim1      string  `kit:"flag" help:"dimension1 filter (e.g. SEX_BTSX)"`
	Limit     int     `kit:"flag,inherit" help:"max results"`
	Client    *Client `kit:"inject"`
}

type countriesInput struct {
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listIndicators(ctx context.Context, in indicatorsInput, emit func(*Indicator) error) error {
	inds, err := in.Client.Indicators(ctx, in.Search, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range inds {
		if err := emit(&inds[i]); err != nil {
			return err
		}
	}
	return nil
}

func listData(ctx context.Context, in dataInput, emit func(*DataPoint) error) error {
	pts, err := in.Client.GetData(ctx, in.Indicator, in.Country, in.Year, in.Dim1, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range pts {
		if err := emit(&pts[i]); err != nil {
			return err
		}
	}
	return nil
}

func listCountries(ctx context.Context, in countriesInput, emit func(*Country) error) error {
	countries, err := in.Client.Countries(ctx, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range countries {
		if err := emit(&countries[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns an indicator code or URL into a (type, id) pair.
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty whogho reference")
	}
	return "indicator", strings.ToUpper(strings.Trim(input, "/")), nil
}

// Locate returns the canonical API URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "indicator":
		return DefaultConfig().BaseURL + "/" + id, nil
	case "country":
		return DefaultConfig().BaseURL + "/DIMENSION/COUNTRY/DimensionValues", nil
	case "datapoint":
		return DefaultConfig().BaseURL + "/" + id, nil
	default:
		return "", errs.Usage("whogho has no resource type %q", uriType)
	}
}

// mapErr converts a library error into the kit error kind.
func mapErr(err error) error {
	return err
}
