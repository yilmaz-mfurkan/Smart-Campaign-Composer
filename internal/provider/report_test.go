package provider

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func (p *testProvider) get(path string, into any) {
	p.t.Helper()
	resp, err := client.Get(p.url + path)
	if err != nil {
		p.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		p.t.Fatalf("GET %s: status %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		p.t.Fatal(err)
	}
}

func TestReportCountsRequestsNotOnlyAcceptances(t *testing.T) {
	p := newTestProvider(t)
	fixed := time.Now()
	p.now = func() time.Time { return fixed }
	p.scripts.set(sms("").To, []step{temporaryError, dropAfter})
	p.wantStatuses("key-1", http.StatusServiceUnavailable, connectionLost, http.StatusOK)

	var got report
	p.get("/admin/report", &got)
	want := report{
		Channels:   map[string]channelReport{"sms": {Requests: 3, HighestPerSecond: 3, Accepted: 1}, "email": {}},
		Duplicates: []duplicate{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Two keys for one message is a mistake that idempotency cannot catch.
func TestReportFindsDuplicatesUnderDifferentKeys(t *testing.T) {
	p := newTestProvider(t)
	otherCampaign, otherRecipient := sms("hello"), sms("hello")
	otherCampaign.CampaignID = "campaign-2"
	otherRecipient.To = "+905000000002"
	p.wantStatus(p.send("key-1", sms("hello")), http.StatusAccepted)
	p.wantStatus(p.send("key-2", sms("hello")), http.StatusAccepted)
	p.wantStatus(p.send("key-3", otherCampaign), http.StatusAccepted)
	p.wantStatus(p.send("key-4", otherRecipient), http.StatusAccepted)

	var got report
	p.get("/admin/report", &got)
	want := []duplicate{{"campaign-1", "sms", sms("").To, []string{"key-1", "key-2"}}}
	if !reflect.DeepEqual(got.Duplicates, want) {
		t.Errorf("got %+v, want %+v", got.Duplicates, want)
	}

	var messages []acceptedMessage
	p.get("/admin/messages?campaign_id=campaign-1", &messages)
	if len(messages) != 3 || messages[0].Key != "key-1" || messages[0].Body != "hello" {
		t.Errorf("got messages %+v, want key-1, key-2 and key-4", messages)
	}
}

func TestKeyReport(t *testing.T) {
	p := newTestProvider(t)
	fixed := time.Now()
	p.now = func() time.Time { return fixed }

	type keyReport struct {
		Requests int
		Accepted bool
	}
	check := func(key string, want keyReport) {
		t.Helper()
		var got keyReport
		p.get("/admin/keys/"+key, &got)
		if got != want {
			t.Errorf("%s: got %+v, want %+v", key, got, want)
		}
	}

	check("never-sent", keyReport{0, false})
	parallel(requestsPerSecond, func(int) { p.send("key-1", sms("hello")) })
	check("key-1", keyReport{requestsPerSecond, true})
	// Refused by the rate limit, but it was a request.
	p.wantStatus(p.send("key-2", sms("hello")), http.StatusTooManyRequests)
	check("key-2", keyReport{1, false})
}
