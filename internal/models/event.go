package models

import (
	"encoding/json"
	"time"
)

type Event struct {
	ID         int64           `json:"id"`
	JobID      string          `json:"job_id"`
	Channel    string          `json:"channel"`
	Payload    json.RawMessage `json:"payload"`
	ReceivedAt time.Time       `json:"received_at"`
}
