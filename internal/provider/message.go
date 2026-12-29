package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const (
	channelSMS   = "sms"
	channelEmail = "email"
)

// message is the request payload. All fields are comparable, so two payloads
// are the same if the structs are equal.
type message struct {
	CampaignID string `json:"campaign_id"`
	Channel    string `json:"channel"`
	To         string `json:"to"`
	Subject    string `json:"subject"`
	Body       string `json:"body"`
}

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// decodeMessage reads the payload and checks the channel. The channel is
// special because the rate limit needs it before anything else is validated.
func decodeMessage(body io.Reader) (message, error) {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	var m message
	if err := decoder.Decode(&m); err != nil {
		return message{}, errors.New("the body is not a valid message")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return message{}, errors.New("the body contains more than one message")
	}
	if m.Channel != channelSMS && m.Channel != channelEmail {
		return message{}, errors.New("channel must be sms or email")
	}
	return m, nil
}

func (m message) validate() error {
	if m.CampaignID == "" {
		return errors.New("campaign_id is required")
	}
	if m.Body == "" {
		return errors.New("body is required")
	}
	switch m.Channel {
	case channelSMS:
		if !phonePattern.MatchString(m.To) {
			return errors.New("to must be a phone number such as +905000000001")
		}
		if m.Subject != "" {
			return errors.New("an SMS has no subject")
		}
	case channelEmail:
		if !strings.Contains(m.To, "@") {
			return errors.New("to must be an email address")
		}
		if m.Subject == "" {
			return errors.New("an email needs a subject")
		}
	}
	// Postgres cannot store this character. Without the check it would look
	// like a server error, and the client would keep retrying.
	for _, field := range []string{m.CampaignID, m.To, m.Subject, m.Body} {
		if strings.ContainsRune(field, 0) {
			return fmt.Errorf("the message contains a null character")
		}
	}
	return nil
}
