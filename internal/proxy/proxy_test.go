package proxy

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const realJSON = `[{"remarks":"Example","outbounds":[{"protocol":"vless","tag":"proxy","settings":{"vnext":[{"address":"node.example.com","port":443,"users":[{"id":"fixture-user"}]}]},"streamSettings":{"network":"xhttp","security":"reality","xhttpSettings":{"extra":{"xPaddingKey":"fixture"}}}},{"protocol":"freedom","tag":"direct"}]}]`
const dummyJSON = `[{"remarks":"App not supported","outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"0.0.0.0","port":1}]}}]}]`
const boxJSON = `{"outbounds":[{"type":"vless","tag":"fixture","server":"node.example.com","server_port":443,"uuid":"fixture-user"}]}`
const linkList = "vless://fixture-user@node.example.com:443?security=reality#Example\n"

func TestInspect(t *testing.T) {
	cases := []struct {
		name, body, format string
		ok                 bool
	}{
		{"xray", realJSON, "xray-json", true},
		{"singbox", boxJSON, "singbox-json", true},
		{"links", linkList, "links", true},
		{"base64", base64.StdEncoding.EncodeToString([]byte(linkList)), "links", true},
		{"metadata", "#profile-title: Example\nhapp://routing/off\n" + linkList, "links", true},
		{"placeholder", dummyJSON, "", false},
		{"html", "<!doctype html><h1>Sign in</h1>", "", false},
		{"invalid-json", "[broken", "", false},
		{"ciphertext", "x39l2YjdSth4nIAQ==", "", false},
		{"empty", " ", "", false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			info, err := Inspect([]byte(tt.body))
			if (err == nil) != tt.ok {
				t.Fatalf("unexpected result: %+v %v", info, err)
			}
			if tt.ok && (info.Format != tt.format || info.Nodes != 1) {
				t.Fatalf("unexpected inspection: %+v", info)
			}
		})
	}
}

type fakeRunner struct {
	calls       atomic.Int32
	conversions atomic.Int32
	fail        atomic.Bool
	hwid        string
}

func (f *fakeRunner) Fetch(_ context.Context, _ Subscription, hwid, ua string) ([]byte, error) {
	f.calls.Add(1)
	if hwid != f.hwid {
		return nil, errors.New("wrong machine ID")
	}
	if ua != "Happ/4.8.3" {
		return nil, errors.New("wrong UA")
	}
	if f.fail.Load() {
		return []byte(dummyJSON), nil
	}
	return []byte(realJSON), nil
}
func (f *fakeRunner) Convert(_ context.Context, _ []byte, format string) ([]byte, error) {
	f.conversions.Add(1)
	if format == "singbox" {
		return []byte(boxJSON), nil
	}
	return []byte(linkList), nil
}

func setup(t *testing.T) (*Server, *fakeRunner, Config) {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{MachineIDFile: filepath.Join(dir, "machine-id"), CacheDir: filepath.Join(dir, "cache"),
		Subscriptions: []Subscription{{ID: "fixture", Name: "Example", URL: "happ://crypt4/opaque", Enabled: true}, {ID: "off", Enabled: false}}}
	if err := os.WriteFile(cfg.MachineIDFile, []byte("fixture-machine-id\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{hwid: "fixture-machine-id"}
	s, err := New(context.Background(), cfg, runner)
	if err != nil {
		t.Fatal(err)
	}
	return s, runner, cfg
}
func request(s *Server, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "http://127.0.0.1:8089"+path, nil)
	r.RemoteAddr = "127.0.0.1:12345"
	s.ServeHTTP(w, r)
	return w
}

func TestFetchPreservesProviderAndCaches(t *testing.T) {
	s, f, cfg := setup(t)
	w := request(s, "/sub/fixture")
	if w.Code != 200 || w.Body.String() != realJSON {
		t.Fatalf("raw response changed: %d %s", w.Code, w.Body)
	}
	_ = request(s, "/sub/fixture")
	if f.calls.Load() != 1 {
		t.Fatal("cache miss")
	}
	restarted, err := New(context.Background(), cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	if request(restarted, "/sub/fixture").Body.String() != realJSON || f.calls.Load() != 1 {
		t.Fatal("cache not restored")
	}
	if request(s, "/sub/off").Code != 404 {
		t.Fatal("disabled subscription exposed")
	}
}

func TestBadRefreshKeepsLastGoodAndDoesNotOverwriteDisk(t *testing.T) {
	s, f, _ := setup(t)
	_ = request(s, "/sub/fixture")
	before, _ := os.ReadFile(s.cachePath("fixture"))
	f.fail.Store(true)
	e := s.entries["fixture"]
	e.mu.Lock()
	e.cache.FetchedAt = time.Now().Add(-24 * time.Hour)
	e.mu.Unlock()
	w := request(s, "/sub/fixture")
	if w.Code != 200 || w.Body.String() != realJSON || w.Header().Get("X-Happ-Cache") != "stale" {
		t.Fatal("last good subscription lost")
	}
	after, _ := os.ReadFile(s.cachePath("fixture"))
	if string(before) != string(after) {
		t.Fatal("failed refresh overwrote cache")
	}
	s2, f2, _ := setup(t)
	f2.fail.Store(true)
	if request(s2, "/sub/fixture").Code != 502 {
		t.Fatal("dummy config served on first fetch")
	}
}

func TestIdentityChangeInvalidatesCache(t *testing.T) {
	s, f, cfg := setup(t)
	_ = request(s, "/sub/fixture")
	if err := os.WriteFile(cfg.MachineIDFile, []byte("another-device"), 0600); err != nil {
		t.Fatal(err)
	}
	f.hwid = "another-device"
	s2, err := New(context.Background(), cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.entries["fixture"].cache.Raw) != 0 {
		t.Fatal("cache reused for another identity")
	}
	_ = request(s2, "/sub/fixture")
	if f.calls.Load() != 2 {
		t.Fatal("new identity not fetched")
	}
}

func TestConcurrentRequestsFetchOnlyOnce(t *testing.T) {
	s, f, _ := setup(t)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := request(s, "/sub/fixture"); w.Code != 200 {
				t.Errorf("HTTP %d", w.Code)
			}
		}()
	}
	wg.Wait()
	if f.calls.Load() != 1 {
		t.Fatalf("made %d fetches", f.calls.Load())
	}
}

func TestConversionAndHTTPBoundary(t *testing.T) {
	s, f, _ := setup(t)
	for i := 0; i < 2; i++ {
		if request(s, "/sub/fixture?format=singbox").Body.String() != boxJSON {
			t.Fatal("conversion failed")
		}
	}
	if f.conversions.Load() != 1 {
		t.Fatal("conversion cache miss")
	}
	if request(s, "/sub/fixture?format=unknown").Code != 400 {
		t.Fatal("invalid format accepted")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "http://attacker.example/sub/fixture", nil))
	if w.Code != 403 {
		t.Fatal("nonlocal Host accepted")
	}
	w = httptest.NewRecorder()
	r := httptest.NewRequest("POST", "http://127.0.0.1:8089/refresh?id=fixture", nil)
	r.Header.Set("Origin", "https://attacker.example")
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross origin mutation accepted")
	}
}

func TestStatusRemainsResponsiveDuringFetch(t *testing.T) {
	s, _, _ := setup(t)
	e := s.entries["fixture"]
	e.mu.Lock()
	defer e.mu.Unlock()
	w := request(s, "/status")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"refreshing":true`) {
		t.Fatal("status blocked or missing refresh indication")
	}
	if strings.Contains(w.Body.String(), "opaque") {
		t.Fatal("status leaked subscription URL")
	}
}

func TestReadHWIDAndConfiguration(t *testing.T) {
	_, _, cfg := setup(t)
	for _, invalid := range []string{"", "  ", "a\nb", "a b"} {
		os.WriteFile(cfg.MachineIDFile, []byte(invalid), 0600)
		if _, err := ReadHWID(cfg.MachineIDFile); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
	cfg.Subscriptions[0].ID = "../escape"
	if cfg.Validate() == nil {
		t.Fatal("path traversal ID accepted")
	}
	cfg.Subscriptions[0].ID = "fixture"
	cfg.Subscriptions[0].URL = "http://unencrypted.example"
	if cfg.Validate() == nil {
		t.Fatal("non-HTTPS source accepted")
	}
}

func TestSubscriptionSourceURLs(t *testing.T) {
	for _, value := range []string{
		"happ://crypt4/opaque", "happ://crypt5/opaque",
		"https://provider.example/sub/token",
		"https://provider.example:8443/sub?key=key02&format=json",
		"https://[2001:db8::1]/sub", "HTTPS://provider.example/sub",
	} {
		cfg := Config{Subscriptions: []Subscription{{ID: "fixture", URL: value, Enabled: true}}}
		if err := cfg.Validate(); err != nil {
			t.Errorf("valid source rejected %q: %v", value, err)
		}
	}
	for _, value := range []string{
		"", "https://", "https:///missing-host", "http://provider.example/sub",
		"file:///etc/passwd", "https://provider.example:99999/sub",
		"https://provider.example/sub\ninjected", "https://provider.example/has space",
	} {
		cfg := Config{Subscriptions: []Subscription{{ID: "fixture", URL: value, Enabled: true}}}
		if cfg.Validate() == nil {
			t.Errorf("invalid source accepted %q", value)
		}
	}
}

func TestBoundedHelperOutput(t *testing.T) {
	b := &boundedBuffer{limit: 3}
	if _, err := b.Write([]byte("123")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte("4")); err == nil {
		t.Fatal("output limit not enforced")
	}
	b = &boundedBuffer{limit: 3}
	if _, err := io.Copy(b, strings.NewReader("1234")); err == nil {
		t.Fatal("io.Copy bypassed helper output limit")
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("HAPP_TEST_HELPER") == "1" {
		encoded, _ := json.Marshal(os.Args[1:])
		_ = os.WriteFile(os.Getenv("HAPP_TEST_ARGS"), encoded, 0600)
		if os.Getenv("HAPP_TEST_FAIL") == "1" {
			os.Stderr.WriteString("secret-provider-token https://private.example/token")
			os.Exit(1)
		}
		os.Stdout.WriteString(realJSON)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRealSubprocessContractAndErrorRedaction(t *testing.T) {
	t.Setenv("HAPP_TEST_HELPER", "1")
	argsFile := filepath.Join(t.TempDir(), "args.json")
	t.Setenv("HAPP_TEST_ARGS", argsFile)
	h := HPWNR{Path: os.Args[0]}
	sub := Subscription{UserAgent: "Happ/custom"}
	for _, source := range []string{`happ://crypt4/shell;&literal`, "https://provider.example/sub?token=fixture&format=json"} {
		sub.URL = source
		data, err := h.Fetch(context.Background(), sub, "test-hwid", "Happ/default")
		if err != nil || string(data) != realJSON {
			t.Fatalf("helper failed: %v", err)
		}
		var args []string
		raw, _ := os.ReadFile(argsFile)
		json.Unmarshal(raw, &args)
		want := []string{sub.URL, "fetch", "ua", "Happ/custom", "hwid", "test-hwid", "raw", "stdout"}
		if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
			t.Fatalf("wrong helper arguments: %v", args)
		}
	}
	t.Setenv("HAPP_TEST_FAIL", "1")
	_, err := h.Fetch(context.Background(), sub, "test-hwid", "Happ/default")
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "private.example") {
		t.Fatal("helper stderr leaked")
	}
}

var _ http.Handler = (*Server)(nil)

func TestLANAccessAndLocalControl(t *testing.T) {
	s, _, _ := setup(t)
	// Model addresses resolved from a LAN interface, including an IPv6 address.
	s.bindings = append(s.bindings, "192.168.1.1:8089", "[fd00::1]:8089", "[fe80::1%br-lan]:8089")
	for _, address := range s.bindings {
		s.allowedHosts[hostPart(address)] = true
	}
	for _, address := range []string{"192.168.1.1:8089", "[fd00::1]:8089"} {
		r := httptest.NewRequest("GET", "http://"+address+"/sub/fixture", nil)
		r.RemoteAddr = "192.168.1.20:12345"
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != realJSON {
			t.Fatalf("LAN request failed: %d", w.Code)
		}
	}
	for _, path := range []string{"/status", "/refresh?id=fixture"} {
		for _, host := range []string{"192.168.1.1:8089", "127.0.0.1:8089"} {
			r := httptest.NewRequest("POST", "http://"+host+path, nil)
			r.RemoteAddr = "192.168.1.20:12345" // A forged localhost Host must not grant access.
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatal("LAN client could access control endpoint")
			}
		}
	}
	if request(s, "/status").Code != 200 {
		t.Fatal("localhost control stopped working")
	}
	urls := s.subscriptionURLs("fixture")
	if len(urls) != 3 || strings.Contains(strings.Join(urls, ""), "fe80") {
		t.Fatalf("unusable URLs advertised: %v", urls)
	}
	r := httptest.NewRequest("GET", "http://192.168.1.10:8089/healthz", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("unconfigured WAN Host accepted")
	}
}
