package ingest

import (
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func sample() Batch {
	return Batch{
		Project: "sample-board", Channel: "extension", Browser: "firefox", Version: "1.3.0",
		InstallationID: "be865ab6-0994-4fd7-8e99-66ed62c50cb8",
		Events: []Event{{
			ID:     "ea4a01f4-03ee-4bc4-8420-64c5343e79f7",
			FlowID: "d6222215-28ff-4f4e-9dc1-a6395e531ee5",
			Seq:    1, OccurredAt: time.Now().UTC().Truncate(time.Millisecond),
			Name: "task_opened", Props: map[string]string{"mode": "pro"},
		}},
	}
}

func editor() Batch {
	b := sample()
	b.Project = "sample-editor"
	b.Events[0].Name = "document_opened"
	b.Events[0].Props = map[string]string{"input": "file"}
	return b
}

func TestValidate(t *testing.T) {
	web := sample()
	web.Channel = "web"
	web.Version = ""
	web.InstallationID = ""
	unlinked := sample()
	unlinked.Unlinked = true
	unlinked.InstallationID = ""
	for _, b := range []Batch{sample(), editor(), web, unlinked} {
		if err := b.Validate(time.Now(), testdb.Projects[b.Project]); err != nil {
			t.Fatal(err)
		}
	}
	for name, change := range map[string]func(*Batch){
		"unlinked with ID":         func(b *Batch) { b.Unlinked = true },
		"unlinked without version": func(b *Batch) { *b = unlinked; b.Version = "" },
		"unlinked web flag":        func(b *Batch) { *b = web; b.Unlinked = true },
		"empty":                    func(b *Batch) { b.Events = nil },
		"too many": func(b *Batch) {
			for len(b.Events) < 51 {
				b.Events = append(b.Events, b.Events[0])
			}
		},
		"unknown project":     func(b *Batch) { b.Project = "private" },
		"unknown channel":     func(b *Batch) { b.Channel = "other" },
		"browser":             func(b *Batch) { b.Browser = "c" },
		"version":             func(b *Batch) { b.Version = "user@example.org" },
		"installation":        func(b *Batch) { b.InstallationID = "" },
		"web identity":        func(b *Batch) { b.Channel = "web"; b.Version = "" },
		"editor web":          func(b *Batch) { *b = editor(); b.Channel = "web"; b.Version = ""; b.InstallationID = "" },
		"event id":            func(b *Batch) { b.Events[0].ID = "fake" },
		"flow id":             func(b *Batch) { b.Events[0].FlowID = "" },
		"sequence":            func(b *Batch) { b.Events[0].Seq = 0 },
		"future":              func(b *Batch) { b.Events[0].OccurredAt = time.Now().Add(time.Hour) },
		"expired":             func(b *Batch) { b.Events[0].OccurredAt = time.Now().Add(-26 * time.Hour) },
		"wrong project event": func(b *Batch) { b.Events[0].Name = "document_ready" },
		"property":            func(b *Batch) { b.Events[0].Props["url"] = "private" },
		"value":               func(b *Batch) { b.Events[0].Props["mode"] = "private" },
		"wrong property":      func(b *Batch) { b.Events[0].Name = "task_edited" },
		"missing theme":       func(b *Batch) { *b = editor(); b.Events[0].Name = "theme_selected"; b.Events[0].Props = nil },
	} {
		t.Run(name, func(t *testing.T) {
			b := sample()
			change(&b)
			if b.Validate(time.Now(), testdb.Projects[b.Project]) == nil {
				t.Fatal("accepted invalid batch")
			}
		})
	}
}
