package employees

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

type invitation struct {
	ID      string    `json:"membership_id"`
	Token   string    `json:"invitation_token"`
	Expires time.Time `json:"expires_at"`
}

var platformClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (m *Module) invite(ctx context.Context, email, bearer string) (invitation, int) {
	data, _ := json.Marshal(map[string]string{"email": email})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.inviteURL, bytes.NewReader(data))
	if err != nil {
		return invitation{}, 502
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", bearer)
	resp, err := platformClient.Do(req)
	if err != nil {
		return invitation{}, 502
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return invitation{}, resp.StatusCode
	}
	var result invitation
	if resp.StatusCode != 201 || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result) != nil || result.ID == "" || result.Token == "" {
		return invitation{}, 502
	}
	return result, 201
}
