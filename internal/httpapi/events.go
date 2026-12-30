package httpapi

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/campaign"
)

const (
	// keepaliveEvery is shorter than the 60 seconds after which nginx closes a silent
	// connection.
	keepaliveEvery = 15 * time.Second
	// writeLimit ends the stream of a browser that no longer reads.
	writeLimit = 10 * time.Second
)

// events sends the campaign as Server-Sent Events: first its state, then every change.
func (a *API) events(w http.ResponseWriter, r *http.Request) {
	id, ok := a.campaignID(w, r)
	if !ok {
		return
	}
	events, stop, err := a.service.Watch(r.Context(), id)
	if err != nil {
		a.fail(w, r, "", "", err)
		return
	}
	defer stop()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // nginx would collect the events otherwise
	stream := http.NewResponseController(w)
	send := func(text string) bool {
		if stream.SetWriteDeadline(time.Now().Add(writeLimit)) != nil {
			return false
		}
		if _, err := w.Write([]byte(text)); err != nil {
			return false
		}
		return stream.Flush() == nil
	}

	keepalive := time.NewTicker(a.keepalive)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if !send(":\n\n") {
				return
			}
		case e, ok := <-events:
			if !ok {
				return // too slow, a shutdown or an error. The browser connects again
			}
			text, err := eventText(e)
			if err != nil {
				a.log.Error("cannot write an event", "campaign_id", id, "error", err)
				return
			}
			if !send(text) || e.View.Status == campaign.Completed {
				return
			}
		}
	}
}

// eventText is one event. JSON never contains a line break, which would end the data.
func eventText(e campaign.Event) (string, error) {
	name := "state"
	var body any = deliveryEventJSON{Version: e.View.Version, ReadAt: timestamp(e.View.ReadAt), Delivery: toDelivery(e.View.Delivery)}
	if e.OnlyDelivery {
		name = "delivery"
	} else {
		var err error
		if body, err = toCampaign(e.View); err != nil {
			return "", err
		}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("event: %s\ndata: %s\n\n", name, data), nil
}
