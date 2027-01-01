package contracts

import "testing"

func TestSettings(t *testing.T) {
	valid := func() Settings {
		return Settings{
			ID: "sample", Name: "Sample", Channels: []string{"web"}, Origins: []string{"https://app.example.org", "http://localhost:3000"},
			Steps: []string{"load", "save"}, Events: map[string]Property{"load": {Key: "mode", Values: []string{"plain"}}, "save": {Source: "plain"}},
		}
	}
	if err := valid().Validate(); err != nil {
		t.Fatal(err)
	}
	for label, mutate := range map[string]func(*Settings){
		"linked lifetime":   func(p *Settings) { p.AllTime = true; p.WebRetention = true },
		"event lifetime":    func(p *Settings) { p.AllTime = true; p.Channels = []string{"event"} },
		"invalid site":      func(p *Settings) { p.Website = "http://example.org" },
		"site path":         func(p *Settings) { p.Website = "https://example.org/about" },
		"site port":         func(p *Settings) { p.Website = "https://example.org:8080" },
		"invalid slug":      func(p *Settings) { p.ID = "../sample" },
		"no channels":       func(p *Settings) { p.Channels = nil },
		"unknown channel":   func(p *Settings) { p.Channels = []string{"other"} },
		"wrong scope":       func(p *Settings) { p.Channels = []string{"extension"}; p.WebRetention = true },
		"wildcard":          func(p *Settings) { p.Origins = []string{"https://*.example.org"} },
		"firefox web":       func(p *Settings) { p.Origins = []string{FirefoxExtensionOrigins} },
		"chrome wildcard":   func(p *Settings) { p.Channels = []string{"extension"}; p.Origins = []string{"chrome-extension://*"} },
		"credentials":       func(p *Settings) { p.Origins = []string{"https://me@app.example.org"} },
		"insecure":          func(p *Settings) { p.Origins = []string{"http://app.example.org"} },
		"path":              func(p *Settings) { p.Origins = []string{"https://app.example.org/path"} },
		"empty step":        func(p *Settings) { p.Steps[1] = "" },
		"no goal":           func(p *Settings) { p.Steps = p.Steps[:1] },
		"duplicate":         func(p *Settings) { p.Error = "load" },
		"undefined":         func(p *Settings) { p.Stop = "stop" },
		"unknown dimension": func(p *Settings) { p.Dimension = "save" },
		"unknown feature":   func(p *Settings) { p.FeatureEvents = []string{"unknown"} },
		"duplicate feature": func(p *Settings) { p.FeatureEvents = []string{"save", "save"} },
		"reserved":          func(p *Settings) { p.Events["constructor"] = Property{} },
		"missing source":    func(p *Settings) { p.Events["save"] = Property{Source: "full"} },
		"free text":         func(p *Settings) { p.Events["save"] = Property{Key: "text"} },
		"url":               func(p *Settings) { p.Events["save"] = Property{Key: "target", Values: []string{"https://site.test"}} },
	} {
		p := valid()
		mutate(&p)
		if p.Validate() == nil {
			t.Errorf("%s was accepted", label)
		}
	}
}

func TestIconOrigin(t *testing.T) {
	p := Settings{Origins: []string{"chrome-extension://example", "https://app.example.org"}}
	if p.IconOrigin() != "https://app.example.org" {
		t.Fatal("missing default website")
	}
	p.Website = "https://example.org/"
	if p.IconOrigin() != "https://example.org" || len(p.Origins) != 2 {
		t.Fatal("website must not change allowed origins")
	}
	p = Settings{}
	if p.IconOrigin() != "" {
		t.Fatal("unexpected site")
	}
}

func TestProjectLabels(t *testing.T) {
	p := Settings{
		ID: "sample", Name: "Sample", Channels: []string{"web"}, Steps: []string{"open", "save"},
		Error: "failed", Events: map[string]Property{"open": {}, "save": {}, "failed": {}},
		EventLabels:  map[string]string{"open": "Open a draft"},
		ErrorReasons: map[string]ErrorDisplay{"other": {Label: "Save failed", Category: "Storage"}},
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.Events["failed"] = Property{Key: "cause", Values: []string{"full"}, Required: true}
	if p.Validate() == nil {
		t.Fatal("accepted a missing reason for a required property")
	}
	p.ErrorReasons = map[string]ErrorDisplay{"full": {Category: "Storage"}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []ErrorDisplay{{}, {Label: " "}, {Category: "two\nlines"}} {
		p.ErrorReasons["full"] = invalid
		if p.Validate() == nil {
			t.Errorf("accepted invalid display settings %+v", invalid)
		}
	}
	p.ErrorReasons = nil
	p.EventLabels["unregistered"] = "Example"
	if p.Validate() == nil {
		t.Fatal("accepted label for unregistered event")
	}
}
