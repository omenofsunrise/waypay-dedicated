package sdk

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"time"
)

type Event struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

type Subscription struct {
	Name   string
	Event  string
	Handle func(context.Context, Event) error
}

type PublishEvent func(context.Context, *sql.Tx, string, any) error

var eventPattern = regexp.MustCompile(`^([a-z][a-z0-9_-]*(?:\.[a-z][a-z0-9_-]*)*)\.[a-z][a-z0-9_-]*\.v[1-9][0-9]*$`)

func EventOwner(event string) (string, bool) {
	parts := eventPattern.FindStringSubmatch(event)
	if len(parts) != 2 {
		return "", false
	}
	return parts[1], true
}
