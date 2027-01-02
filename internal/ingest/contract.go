package ingest

import (
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/tonic20/extworks-analytics/contracts"
)

type Batch struct {
	Unlinked       bool    `json:"unlinked,omitempty"`
	Project        string  `json:"-"` // Resolved from the write key before validation.
	Channel        string  `json:"channel"`
	Browser        string  `json:"browser"`
	Version        string  `json:"version,omitempty"`
	InstallationID string  `json:"installation_id,omitempty"`
	Events         []Event `json:"events"`
}

type Event struct {
	ID         string            `json:"event_id"`
	FlowID     string            `json:"flow_id,omitempty"`
	Seq        int32             `json:"seq,omitempty"`
	OccurredAt time.Time         `json:"occurred_at"`
	Name       string            `json:"name"`
	Props      map[string]string `json:"props,omitempty"`
	Activity   *Activity         `json:"activity,omitempty"`
}

// Activity is consumed at commit. Only successful member actions include an ID.
type Activity struct {
	Source    string `json:"source"`
	AccountID string `json:"account_id,omitempty"`
}

func (a Activity) valid() bool {
	switch a.Source {
	case "web":
		return uuid4.MatchString(a.AccountID)
	case "mcp":
		return a.AccountID == "" || uuid4.MatchString(a.AccountID)
	case "guest":
		return a.AccountID == ""
	}
	return false
}

var (
	uuid4      = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	release    = regexp.MustCompile("^[0-9]{1,5}([.][0-9]{1,5}){1,3}$")
	errInvalid = errors.New("invalid batch")
)

func (b Batch) Validate(now time.Time, project contracts.Settings) error {
	if project.ID != b.Project || !project.Has(b.Channel) || len(b.Events) == 0 || len(b.Events) > 50 {
		return errInvalid
	}
	if b.Unlinked && (b.Channel != "extension" || b.InstallationID != "") {
		return errInvalid
	}
	switch b.Browser {
	case "chrome", "firefox", "edge", "safari", "other":
	default:
		return errInvalid
	}
	switch b.Channel {
	case "event":
		if b.InstallationID != "" || (b.Version != "" && !release.MatchString(b.Version)) {
			return errInvalid
		}
	case "extension":
		if !release.MatchString(b.Version) || (!b.Unlinked && !uuid4.MatchString(b.InstallationID)) {
			return errInvalid
		}
	case "web":
		if b.Version != "" || b.InstallationID != "" && (!project.WebRetention || !uuid4.MatchString(b.InstallationID)) {
			return errInvalid
		}
	default:
		return errInvalid
	}
	// Leave room for clock skew on both sides of the SDK's 24-hour retry window.
	const skew = 5 * time.Minute
	for _, e := range b.Events {
		if e.Activity != nil && (b.Channel == "extension" || b.InstallationID != "" || !e.Activity.valid()) {
			return errInvalid
		}
		if !uuid4.MatchString(e.ID) {
			return errInvalid
		}
		if b.Channel == "event" {
			if e.FlowID != "" || e.Seq != 0 {
				return errInvalid
			}
		} else if !uuid4.MatchString(e.FlowID) || e.Seq < 1 {
			return errInvalid
		}
		if e.OccurredAt.Before(now.Add(-24*time.Hour-skew)) || e.OccurredAt.After(now.Add(skew)) {
			return errInvalid
		}
		rule, ok := project.Events[e.Name]
		if rule.ServerOnly && (b.InstallationID != "" || b.Channel == "extension") {
			return errInvalid
		}
		if !ok || len(e.Props) > 1 || rule.Required && len(e.Props) == 0 {
			return errInvalid
		}
		for key, value := range e.Props {
			if key != rule.Key || !slices.Contains(rule.Values, value) {
				return errInvalid
			}
		}
	}
	return nil
}
