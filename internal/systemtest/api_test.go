package systemtest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testdb"
)

const apiURL = "http://127.0.0.1:8080"

// state is the part of a campaign that these tests need.
type state struct {
	ID            string
	Version       int
	Status        string
	Rule, Intent  json.RawMessage
	Clarification struct {
		ID        string
		Questions []struct {
			ID      string
			Options []struct{ ID string }
		}
	}
	Error    struct{ Code string }
	Snapshot struct{ ID int64 }
	Channels []struct {
		Status  string
		Message json.RawMessage
		Error   struct{ Code string }
	}
	Warnings []struct{ Code string }
	Delivery []struct {
		Channel string
		Counts  struct{ Sent, Pending int }
	}
}

func (s *system) call(method, path string, body any) (c state) {
	s.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		s.t.Fatal(err)
	}
	req, err := http.NewRequest(method, apiURL+path, bytes.NewReader(data))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode/100 != 2 {
		s.t.Fatalf("%s %s: got %d %v: %s", method, path, resp.StatusCode, err, answer)
	}
	if err := json.Unmarshal(answer, &c); err != nil {
		s.t.Fatal(err)
	}
	return c
}

func (s *system) waitForState(id, what string, done func(c state) bool) (c state) {
	s.t.Helper()
	testdb.WaitFor(s.t, what, func() bool {
		c = s.call("GET", "/campaigns/"+id, nil)
		return done(c)
	})
	return c
}

func (s *system) startAPI(program string, env ...string) *process {
	s.t.Helper()
	p := s.start(program, env...)
	testdb.WaitFor(s.t, "the API to be ready", func() bool {
		resp, err := http.Get(apiURL + "/readyz")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
	return p
}

type object = map[string]any

func buildAPI(t *testing.T) (program string) {
	t.Helper()
	program = filepath.Join(t.TempDir(), "api")
	build := exec.Command("go", "build", "-race", "-buildvcs=false", "-o", program,
		"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/cmd/api")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the API: %v\n%s", err, output)
	}
	return program
}

// wantLLM checks what the API says about itself.
func (s *system) wantLLM(want string) {
	s.t.Helper()
	resp, err := http.Get(apiURL + "/config")
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var config struct{ LLM string }
	if err := json.NewDecoder(resp.Body).Decode(&config); err != nil || config.LLM != want {
		s.t.Errorf("the config says %q (%v), want %q", config.LLM, err, want)
	}
}

// approve sends exactly what the marketer sees.
func (s *system) approve(c state) {
	s.t.Helper()
	s.call("POST", "/campaigns/"+c.ID+"/approve", object{"version": c.Version, "snapshot_id": c.Snapshot.ID,
		"acknowledged": []string{"large_audience"}, "rule": c.Rule, "intent": c.Intent, "channels": []string{"sms", "email"},
		"messages": object{"sms": c.Channels[0].Message, "email": c.Channels[1].Message}})
}

// The whole system, with nothing prepared in the database except customers.
func TestAPIProcess(t *testing.T) {
	program := buildAPI(t)
	s := newSystem(t, 0)
	s.exec(`DELETE FROM customers WHERE id > 20`)
	api := s.startAPI(program, "ANTHROPIC_API_KEY=") // as with an empty line in .env
	s.wantLLM("mock")
	s.runWorker()

	// From the brief to the review. The mock wants a confirmation of what it understood.
	c := s.call("POST", "/campaigns", object{"brief": "İzmir'deki müşterilere %20 indirimi SMS ve e-posta ile duyur"})
	path := "/campaigns/" + c.ID
	c = s.waitForState(c.ID, "the question", func(c state) bool { return c.Status == "needs_input" })
	question := c.Clarification.Questions[0]
	s.call("POST", path+"/answers", object{"version": c.Version, "clarification_id": c.Clarification.ID,
		"answers": []object{{"question": question.ID, "option": question.Options[0].ID}}})
	c = s.waitForState(c.ID, "both texts", func(c state) bool {
		return c.Channels[0].Status == "ready" && c.Channels[1].Status == "ready"
	})

	// From the approval to the end, as the browser sees it.
	stream, err := http.Get(apiURL + path + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	s.approve(c)
	var last state
	lines := bufio.NewScanner(stream.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() { // until the API ends the stream
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			last = state{}
			if err := json.Unmarshal([]byte(data), &last); err != nil {
				t.Fatal(err)
			}
		}
	}
	if last.Status != "completed" || len(last.Delivery) != 2 || last.Delivery[0].Counts.Sent != 20 || last.Delivery[1].Counts.Sent != 20 {
		t.Errorf("the last event is %+v", last)
	}
	s.wantReport(20)

	// Stopped while a text is being written and somebody is watching.
	c = s.call("POST", "/campaigns", object{"brief": "İzmir'deki müşterilere %20 indirimi SMS ile duyur"})
	path = "/campaigns/" + c.ID
	c = s.waitForState(c.ID, "the question", func(c state) bool { return c.Status == "needs_input" })
	question = c.Clarification.Questions[0]
	watching, err := http.Get(apiURL + path + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer watching.Body.Close()
	c = s.call("POST", path+"/answers", object{"version": c.Version, "clarification_id": c.Clarification.ID,
		"answers": []object{{"question": question.ID, "option": question.Options[0].ID}}})
	if c.Channels[0].Status != "generating" {
		t.Fatalf("got %+v", c.Channels[0])
	}
	stopped := time.Now()
	api.signal(syscall.SIGTERM)
	<-api.exited
	if took := time.Since(stopped); api.err != nil || took > 4*time.Second {
		t.Errorf("the process ended with %v after %v", api.err, took)
	}
	if logs := api.output.String(); strings.Contains(logs, "İzmir") || strings.Contains(logs, "Merhaba") || strings.Contains(logs, "indirim") {
		t.Error("the logs contain a brief or a text")
	}
	s.startAPI(program)
	if c = s.call("GET", path, nil); c.Channels[0].Status != "incomplete" || c.Channels[0].Error.Code != "interrupted" {
		t.Errorf("after the restart: got %+v", c.Channels[0])
	}
}
