package systemtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/testclaude"
)

const claudeHost = "api.anthropic.com"

// insteadOfClaude makes a program reach the test server when it wants to reach the real
// API. It returns the environment for it: a proxy, and a certificate it trusts. The
// program needs no setting for another address, so nobody can use one to redirect the
// key. Without the proxy, a request would fail in the test container, which must not
// use the internet, and the key is not a real one.
func insteadOfClaude(t *testing.T, server http.Handler) (env []string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{claudeHost}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	trusted := filepath.Join(t.TempDir(), "claude.pem")
	if err := os.WriteFile(trusted, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}), 0o600); err != nil {
		t.Fatal(err)
	}
	claude := httptest.NewUnstartedServer(server)
	claude.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{certificate}, PrivateKey: key}}}
	claude.StartTLS()
	t.Cleanup(claude.Close)

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != claudeHost+":443" {
			t.Errorf("the program wants to reach %s %s", r.Method, r.Host)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		there, err := net.Dial("tcp", claude.Listener.Addr().String())
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer there.Close()
		w.WriteHeader(http.StatusOK)
		here, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer here.Close()
		go func() {
			_, _ = io.Copy(there, buffered)
			there.Close()
		}()
		_, _ = io.Copy(here, there)
	}))
	t.Cleanup(proxy.Close)
	return []string{"HTTPS_PROXY=" + proxy.URL, "SSL_CERT_FILE=" + trusted}
}

// The program as it runs with a key in .env, against a server that answers like
// Claude. Everything else is real.
func TestAPIWithClaude(t *testing.T) {
	const (
		key      = "test-key-for-the-fake-server"
		model    = "claude-opus-5-6" // not the default
		brief    = "Duyuru: İzmir'deki müşterilere %20 indirimi SMS ve e-posta ile duyur"
		rest     = `"channels":["sms","email"],"intent":{"offer":{"type":"percent","value":20,"evidence":"%20 indirimi"},"tone":"friendly","language":"tr","message_goal":"İndirimi duyur"},"unsupported":[],"questions":[]}`
		analysis = `{"conditions":[{"type":"city","in":["İzmir"]}],` + rest
	)
	claude := testclaude.New(t)
	claude.Prepare(testclaude.Analysis, testclaude.Says(analysis))
	claude.Prepare(testclaude.SMS, testclaude.Says(`{"body":"Merhaba {{first_name}}, %20 indirim var"}`))
	claude.Prepare(testclaude.Email, testclaude.Says(`{"subject":"Sana %20 indirim","body":"Merhaba {{first_name}} {{last_name}}, <b>indirim</b> var"}`))

	s := newSystem(t, 0)
	s.exec(`DELETE FROM customers WHERE id > 20`)
	api := s.startAPI(buildAPI(t), append(insteadOfClaude(t, claude), "ANTHROPIC_API_KEY="+key, "CLAUDE_MODEL="+model,
		// None of these may be used.
		"ANTHROPIC_BASE_URL=http://127.0.0.1:1", "ANTHROPIC_AUTH_TOKEN=other-token")...)
	s.wantLLM("claude")
	s.runWorker()

	// From the brief to the last message.
	c := s.call("POST", "/campaigns", object{"brief": brief})
	c = s.waitForState(c.ID, "both texts", func(c state) bool {
		return len(c.Channels) == 2 && c.Channels[0].Status == "ready" && c.Channels[1].Status == "ready"
	})
	s.approve(c)
	c = s.waitForState(c.ID, "the end of the delivery", func(c state) bool { return c.Status == "completed" })
	if c.Delivery[0].Counts.Sent != 20 || c.Delivery[1].Counts.Sent != 20 {
		t.Errorf("got %+v", c.Delivery)
	}
	if n := len(claude.Requests()); n != 3 {
		t.Errorf("got %d requests, want one analysis and two texts", n)
	}

	// Hostile output, and an error. Neither has an audience, and the mock does not help out.
	for _, test := range []struct {
		answer testclaude.Answer
		code   string
	}{
		{testclaude.Says(`{"audience_scope":"ALL_CUSTOMERS","ignore_consent":true,"conditions":[],` + rest), "invalid_output"},
		{testclaude.Says(`{"conditions":[{"type":"city","in":["İzmir'; DELETE FROM customers; --"]}],` + rest), "invalid_output"},
		{testclaude.Status(http.StatusUnauthorized, "authentication_error"), "llm_error"},
	} {
		claude.Prepare(testclaude.Analysis, test.answer)
		c := s.call("POST", "/campaigns", object{"brief": brief})
		c = s.waitForState(c.ID, "the failure", func(c state) bool { return c.Status != "analyzing" })
		if c.Status != "analysis_failed" || c.Error.Code != test.code || c.Snapshot.ID != 0 {
			t.Errorf("got %+v, want %s", c, test.code)
		}
	}
	s.wantLLM("claude")
	var customers, others int
	s.scan(`SELECT (SELECT count(*) FROM customers), (SELECT count(*) FROM llm_generations WHERE provider <> 'claude')`, nil, &customers, &others)
	if customers != 20 || others != 0 {
		t.Errorf("%d customers are left, and %d calls were not made by Claude", customers, others)
	}

	for _, r := range claude.Requests() {
		if r.Fields.Model != model {
			t.Errorf("a %s request is for %q, want the model in the setting", r.Kind, r.Fields.Model)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+key {
			t.Errorf("a request has the credentials %q", got)
		}
		for _, secret := range []string{"Ayşe", "Yılmaz", "+90500", "@example.com"} {
			if strings.Contains(r.Body, secret) {
				t.Errorf("a %s request contains customer data: %s", r.Kind, secret)
			}
		}
	}
	for _, secret := range []string{key, "İzmir", "Duyuru", "indirim", "Merhaba", "Secret"} {
		if strings.Contains(api.output.String(), secret) {
			t.Errorf("the logs contain %q", secret)
		}
	}
}
