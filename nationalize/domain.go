package nationalize

import (
	"context"
	"net/url"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes nationalize as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/nationalize-cli/nationalize"
//
// The init below registers it; the host then dereferences nationalize:// URIs
// by routing to the operations Register installs. The same Domain also builds
// the standalone nationalize binary (see cli.NewApp), so the binary and a host
// share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the nationalize driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "nationalize",
		Hosts:  []string{"api.nationalize.io", "nationalize.io"},
		Identity: kit.Identity{
			Binary: "nationalize",
			Short:  "Predict nationality from a first name.",
			Long: `nationalize predicts the nationality of a person based on their first name.

It calls the free Nationalize.io API (no key required) and prints a JSON record
with the predicted countries ranked by probability, the sample count, and the
name. Use the batch sub-command to predict up to 10 names in one request.`,
			Site: "nationalize.io",
			Repo: "https://github.com/tamnd/nationalize-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:     "predict",
		Group:    "read",
		Single:   true,
		Summary:  "Predict nationality for a first name",
		URIType:  "name",
		Resolver: true,
		Args:     []kit.Arg{{Name: "name", Help: "first name to look up"}},
	}, predictNationality)

	kit.Handle(app, kit.OpMeta{
		Name:    "batch",
		Group:   "read",
		List:    true,
		Summary: "Predict nationality for multiple names",
		URIType: "name",
		Args:    []kit.Arg{{Name: "names", Help: "first names to look up", Variadic: true}},
	}, batchNationality)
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

type predictInput struct {
	Name   string  `kit:"arg"  help:"first name to look up"`
	Client *Client `kit:"inject"`
}

type batchInput struct {
	Names  []string `kit:"arg"  help:"first names to look up"`
	Client *Client  `kit:"inject"`
}

// --- handlers ---

func predictNationality(ctx context.Context, in predictInput, emit func(*Prediction) error) error {
	p, err := in.Client.Predict(ctx, in.Name)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

func batchNationality(ctx context.Context, in batchInput, emit func(*Prediction) error) error {
	ps, err := in.Client.Batch(ctx, in.Names)
	if err != nil {
		return mapErr(err)
	}
	for i := range ps {
		if err := emit(&ps[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	id = namePart(input)
	if id == "" {
		return "", "", errs.Usage("unrecognized nationalize reference: %q", input)
	}
	return "name", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "name" {
		return "", errs.Usage("nationalize has no resource type %q", uriType)
	}
	return "https://api.nationalize.io?name=" + url.QueryEscape(id), nil
}

// --- helpers ---

// namePart extracts the first name from any accepted input.
func namePart(input string) string {
	input = strings.TrimSpace(input)
	if u, err := url.Parse(input); err == nil {
		switch u.Scheme {
		case "http", "https":
			if n := u.Query().Get("name"); n != "" {
				return n
			}
		case "nationalize":
			return strings.Trim(u.Path, "/")
		}
	}
	return strings.Trim(input, "/")
}

func mapErr(err error) error {
	return err
}
