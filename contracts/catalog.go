// Package contracts stores validated project definitions and their ingestion credentials.
package contracts

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Property struct {
	ServerOnly bool     `json:"serverOnly,omitempty"`
	Key        string   `json:"key,omitempty"`
	Values     []string `json:"values,omitempty"`
	Required   bool     `json:"required,omitempty"`
	Source     string   `json:"source,omitempty"`
}

type ErrorDisplay struct {
	Label    string `json:"label,omitempty"`
	Category string `json:"category,omitempty"`
}

type Settings struct {
	Website      string              `json:"website,omitempty"`
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Enabled      bool                `json:"enabled"`
	Channels     []string            `json:"channels"`
	Origins      []string            `json:"origins"`
	WebRetention bool                `json:"webRetention"`
	AllTime      bool                `json:"allTime,omitempty"`
	Steps        []string            `json:"steps"`
	Error        string              `json:"error"`
	Stop         string              `json:"stop"`
	Dimension    string              `json:"dimension,omitempty"`
	Events       map[string]Property `json:"events"`
	// A missing selection uses all additional events. An empty selection hides the card.
	FeatureEvents []string `json:"featureEvents,omitzero"`
	// Report metadata never changes the event contract or the SDK configuration.
	EventLabels  map[string]string       `json:"eventLabels,omitempty"`
	ErrorReasons map[string]ErrorDisplay `json:"errorReasons,omitempty"`
	Funnels      []Funnel                `json:"funnels,omitempty"`
	FunnelID     string                  `json:"-"`
}

// Funnel is a report definition. The same project event may be a step in several funnels.
type Funnel struct {
	ID            string                  `json:"id"`
	Name          string                  `json:"name"`
	Steps         []string                `json:"steps"`
	Error         string                  `json:"error,omitempty"`
	Stop          string                  `json:"stop,omitempty"`
	AllTime       bool                    `json:"allTime,omitempty"`
	Dimension     string                  `json:"dimension,omitempty"`
	FeatureEvents []string                `json:"featureEvents,omitzero"`
	ErrorReasons  map[string]ErrorDisplay `json:"errorReasons,omitempty"`
}

func (f Funnel) Names() []string {
	names := append(slices.Clone(f.Steps), f.FeatureEvents...)
	for _, event := range []string{f.Error, f.Stop, f.Dimension} {
		if event != "" {
			names = append(names, event)
		}
	}
	return names
}

func (p Settings) Funnel(id string) (Settings, bool) {
	if id == "" {
		return p, true
	}
	for _, f := range p.Funnels {
		if f.ID == id {
			p.Steps, p.Stop, p.Error, p.AllTime = f.Steps, f.Stop, f.Error, f.AllTime
			p.Dimension, p.FeatureEvents, p.ErrorReasons = f.Dimension, f.FeatureEvents, f.ErrorReasons
			p.FunnelID, p.Funnels, p.WebRetention = id, nil, false
			if f.AllTime {
				p.Channels = []string{"web"}
			}
			return p, true
		}
	}
	return Settings{}, false
}

func (p Settings) validateFunnels() error {
	if len(p.Funnels) > 16 || p.AllTime {
		return errors.New("use up to 16 additional funnels with a time-limited primary funnel")
	}
	ids := map[string]bool{}
	for _, f := range p.Funnels {
		if ids[f.ID] || !slug.MatchString(f.ID) || !validLabel(f.Name) || f.Name == "" {
			return errors.New("each funnel needs a unique lowercase ID and a display name")
		}
		ids[f.ID] = true
		selected, _ := p.Funnel(f.ID)
		if err := selected.Validate(); err != nil {
			return err
		}
		if f.AllTime {
			for _, name := range f.Names() {
				if !p.Has("web") || !p.Events[name].ServerOnly {
					return errors.New("all-time steps and features require server-only web events")
				}
			}
		}
	}
	return nil
}

func validLabel(s string) bool {
	return strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= 80 && !strings.ContainsFunc(s, unicode.IsControl)
}

func (p Settings) validateLabels() error {
	for key, label := range p.EventLabels {
		if _, ok := p.Events[key]; !ok || label == "" || !validLabel(label) {
			return errors.New("use a registered event and a display name of 1 to 80 characters")
		}
	}
	rule := p.Events[p.Error]
	for reason, display := range p.ErrorReasons {
		// Reports group failures without a property under "other".
		fallback := reason == "other" && !rule.Required
		if p.Error == "" || (!fallback && !slices.Contains(rule.Values, reason)) {
			return errors.New("error settings must refer to a reason on the error event")
		}
		if display == (ErrorDisplay{}) || !validLabel(display.Label) || !validLabel(display.Category) {
			return errors.New("enter an error name or category with up to 80 characters per field")
		}
	}
	return nil
}

type Project struct {
	Settings
	PublicKey  string `json:"publicKey"`
	HasSecret  bool   `json:"hasSecret"`
	Revision   int64  `json:"revision"`
	ServerHash []byte `json:"-"`
}

var slug = regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")
var token = regexp.MustCompile("^[a-z][a-z0-9_]{0,62}$")
var value = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,62}$")

func (p Settings) Has(channel string) bool { return slices.Contains(p.Channels, channel) }

// Firefox assigns a different extension origin to each installation.
const FirefoxExtensionOrigins = "moz-extension://*"

func exactOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || len(origin) > 300 || u.Hostname() == "" || strings.ContainsAny(origin, "* ,") || origin != u.Scheme+"://"+u.Host {
		return false
	}
	switch u.Scheme {
	case "https", "chrome-extension", "moz-extension", "safari-web-extension":
		return true
	case "http":
		return u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	}
	return false
}

func iconSite(origin string) bool {
	if !strings.HasPrefix(origin, "https://") || !exactOrigin(origin) {
		return false
	}
	u, _ := url.Parse(origin)
	return u.Port() == "" || u.Port() == "443"
}

// IconOrigin is independent of permission to send events.
func (p Settings) IconOrigin() string {
	if p.Website != "" {
		return strings.TrimSuffix(p.Website, "/")
	}
	for _, origin := range p.Origins {
		if iconSite(origin) {
			return origin
		}
	}
	return ""
}

func (p Settings) Validate() error {
	if p.AllTime && (len(p.Channels) != 1 || !p.Has("web") || p.WebRetention) {
		return errors.New("all-time funnels require only the web channel without persistent browser IDs")
	}
	if p.Website != "" && !iconSite(p.IconOrigin()) {
		return errors.New("use a public HTTPS website without a path or custom port")
	}
	if !slug.MatchString(p.ID) || strings.TrimSpace(p.Name) == "" || len(p.Name) > 120 {
		return errors.New("use a lowercase project ID and a display name")
	}
	if len(p.Channels) == 0 || len(p.Channels) > 3 || p.WebRetention && !p.Has("web") {
		return errors.New("check channels and web retention")
	}
	for _, ch := range p.Channels {
		if ch != "web" && ch != "extension" && ch != "event" {
			return errors.New("invalid channel")
		}
	}
	if len(p.Origins) > 64 {
		return errors.New("too many origins")
	}
	for _, origin := range p.Origins {
		if origin == FirefoxExtensionOrigins && p.Has("extension") {
			continue
		}
		if !exactOrigin(origin) {
			return errors.New("use exact origins or moz-extension://* with the extension channel")
		}
	}
	if len(p.Steps) < 2 || len(p.Steps) > 16 || len(p.Events) > 128 {
		return errors.New("use 2 to 16 funnel steps and at most 128 events")
	}
	seen := map[string]bool{}
	for _, event := range append(slices.Clone(p.Steps), p.Stop, p.Error) {
		if event == "" {
			continue
		}
		if _, ok := p.Events[event]; !ok || seen[event] {
			return errors.New("steps, stop and error must be distinct registered events")
		}
		seen[event] = true
	}
	if slices.Contains(p.Steps, "") {
		return errors.New("empty funnel step")
	}
	if p.Dimension != "" && p.Events[p.Dimension].Key == "" {
		return errors.New("the breakdown event needs a property")
	}
	features := map[string]bool{}
	for _, name := range p.FeatureEvents {
		if _, ok := p.Events[name]; !ok || features[name] {
			return errors.New("feature usage requires distinct registered events")
		}
		features[name] = true
	}
	for name, rule := range p.Events {
		if !token.MatchString(name) || name == "constructor" {
			return errors.New("use lowercase event names with underscores")
		}
		if p.FunnelID == "" && rule.Source != "" && !slices.Contains(p.Events[p.Steps[0]].Values, rule.Source) {
			return errors.New("unknown event source")
		}
		if rule.Key == "" && !rule.Required && len(rule.Values) == 0 {
			continue
		}
		if !token.MatchString(rule.Key) || len(rule.Values) == 0 || len(rule.Values) > 64 {
			return errors.New("properties require a key and 1 to 64 allowed values")
		}
		for _, v := range rule.Values {
			if !value.MatchString(v) {
				return errors.New("invalid property value")
			}
		}
	}
	if len(p.Funnels) > 0 {
		if err := p.validateFunnels(); err != nil {
			return err
		}
	}
	return p.validateLabels()
}

const columns = `settings,coalesce(public_key,''),server_hash,revision`

func read(row pgx.CollectableRow) (Project, error) {
	var p Project
	err := row.Scan(&p.Settings, &p.PublicKey, &p.ServerHash, &p.Revision)
	p.HasSecret = len(p.ServerHash) > 0
	return p, err
}

func List(ctx context.Context, pool *pgxpool.Pool) ([]Project, error) {
	rows, err := pool.Query(ctx, "SELECT "+columns+" FROM projects ORDER BY settings->>'enabled' DESC,lower(settings->>'name'),id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, read)
}

func Lookup(ctx context.Context, pool *pgxpool.Pool, id string, public bool) (Project, error) {
	field := "id"
	if public {
		field = "public_key"
	}
	rows, err := pool.Query(ctx, "SELECT "+columns+" FROM projects WHERE "+field+"=$1", id)
	if err != nil {
		return Project{}, err
	}
	return pgx.CollectExactlyOneRow(rows, read)
}
