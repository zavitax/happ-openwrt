package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type diskCache struct {
	Key       string    `json:"key"`
	FetchedAt time.Time `json:"fetched_at"`
	Raw       []byte    `json:"raw"`
}

type entry struct {
	mu          sync.Mutex
	sub         Subscription
	key         string
	cache       diskCache
	info        Inspection
	lastAttempt time.Time
	lastError   string
	converted   map[string][]byte
}

type Server struct {
	config       Config
	hwid         string
	runner       Runner
	entries      map[string]*entry
	slots        chan struct{}
	ctx          context.Context
	bindings     []string
	allowedHosts map[string]bool
}

func New(ctx context.Context, cfg Config, runner Runner) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	hwid, err := ReadHWID(cfg.MachineIDFile)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.CacheDir, 0700); err != nil {
		return nil, errors.New("cannot create cache directory")
	}
	s := &Server{config: cfg, hwid: hwid, runner: runner, entries: map[string]*entry{}, slots: make(chan struct{}, 2), ctx: ctx}
	s.bindings = cfg.ListenerAddresses()
	s.allowedHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}
	for _, binding := range s.bindings {
		s.allowedHosts[hostPart(binding)] = true
	}
	for _, sub := range cfg.Subscriptions {
		if !sub.Enabled {
			continue
		}
		sum := sha256.Sum256([]byte(sub.URL + "\x00" + sub.UserAgent + "\x00" + cfg.UserAgent + "\x00" + hwid))
		e := &entry{sub: sub, key: hex.EncodeToString(sum[:]), converted: map[string][]byte{}}
		if raw, err := os.ReadFile(s.cachePath(sub.ID)); err == nil && len(raw) <= 2*MaxPayload {
			var cache diskCache
			if json.Unmarshal(raw, &cache) == nil && cache.Key == e.key && !cache.FetchedAt.After(time.Now().Add(time.Minute)) {
				if info, err := Inspect(cache.Raw); err == nil {
					e.cache, e.info = cache, info
				}
			}
		}
		s.entries[sub.ID] = e
	}
	return s, nil
}

func (s *Server) cachePath(id string) string { return filepath.Join(s.config.CacheDir, id+".json") }

func (s *Server) ListenAddresses() []string { return append([]string(nil), s.bindings...) }

func (s *Server) subscriptionURLs(id string) []string {
	var urls []string
	for _, binding := range s.bindings {
		// Link-local interface zones belong to the client, not the router.
		// Advertise usable IPv4/ULA/global URLs; still listen on link-local IPs.
		if !strings.Contains(binding, "%") {
			urls = append(urls, "http://"+binding+"/sub/"+id)
		}
	}
	return urls
}

func (s *Server) refreshLocked(e *entry, force bool) error {
	now := time.Now()
	if !force && len(e.cache.Raw) > 0 && now.Sub(e.cache.FetchedAt) < time.Duration(s.config.TTLSeconds)*time.Second {
		return nil
	}
	if !force && !e.lastAttempt.IsZero() && now.Sub(e.lastAttempt) < 30*time.Second && e.lastError != "" {
		return errors.New(e.lastError)
	}
	ctx, cancel := context.WithTimeout(s.ctx, time.Duration(s.config.TimeoutSeconds)*time.Second)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return errors.New("refresh queue timed out")
	}
	e.lastAttempt = now
	raw, err := s.runner.Fetch(ctx, e.sub, s.hwid, s.config.UserAgent)
	var info Inspection
	if err == nil {
		info, err = Inspect(raw)
	}
	if err != nil {
		e.lastError = err.Error()
		return err
	}
	e.cache = diskCache{Key: e.key, FetchedAt: time.Now().UTC(), Raw: raw}
	e.info, e.lastError, e.converted = info, "", map[string][]byte{}
	if err := s.persist(e); err != nil {
		e.lastError = "servers refreshed, but cache could not be persisted"
	}
	return nil
}

func (s *Server) persist(e *entry) error {
	data, err := json.Marshal(e.cache)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.config.CacheDir, ".cache-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.cachePath(e.sub.ID))
}

func (s *Server) RunRefreshLoop() {
	// One worker bounds background load; foreground requests share each entry lock.
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		for _, e := range s.entries {
			if s.ctx.Err() != nil {
				return
			}
			e.mu.Lock()
			_ = s.refreshLocked(e, false)
			e.mu.Unlock()
		}
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func hostPart(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if i := strings.IndexByte(host, '%'); i >= 0 {
		host = host[:i]
	}
	return strings.ToLower(host)
}

func localHost(hostport string) bool {
	host := hostPart(hostport)
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func loopbackPeer(remote string) bool {
	ip := net.ParseIP(hostPart(remote))
	return ip != nil && ip.IsLoopback()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !s.allowedHosts[hostPart(r.Host)] {
		http.Error(w, "request Host must match a listening address", http.StatusForbidden)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !s.allowedHosts[hostPart(u.Host)] {
			http.Error(w, "cross-origin request denied", http.StatusForbidden)
			return
		}
	}
	if (r.URL.Path == "/status" || r.URL.Path == "/refresh") && (!loopbackPeer(r.RemoteAddr) || !localHost(r.Host)) {
		http.Error(w, "service control is available on localhost only", http.StatusForbidden)
		return
	}
	switch {
	case r.URL.Path == "/healthz" && r.Method == "GET":
		writeJSON(w, map[string]interface{}{"running": true})
	case r.URL.Path == "/status" && r.Method == "GET":
		s.status(w)
	case r.URL.Path == "/refresh" && r.Method == "POST":
		id := r.URL.Query().Get("id")
		e, ok := s.entries[id]
		if !ok {
			http.Error(w, "unknown enabled subscription", 404)
			return
		}
		// rpcd/LuCI calls should return immediately even on a slow provider.
		if e.mu.TryLock() {
			go func() {
				defer e.mu.Unlock()
				_ = s.refreshLocked(e, true)
			}()
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]bool{"queued": true})
	case strings.HasPrefix(r.URL.Path, "/sub/") && (r.Method == "GET" || r.Method == "HEAD"):
		s.subscription(w, r)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func (s *Server) status(w http.ResponseWriter) {
	list := make([]map[string]interface{}, 0, len(s.entries))
	for _, sub := range s.config.Subscriptions {
		e, ok := s.entries[sub.ID]
		if !ok {
			continue
		}
		if !e.mu.TryLock() {
			list = append(list, map[string]interface{}{
				"id": sub.ID, "name": sub.Name, "refreshing": true,
				"url":  "http://" + s.config.Address() + "/sub/" + sub.ID,
				"urls": s.subscriptionURLs(sub.ID),
			})
			continue
		}
		list = append(list, map[string]interface{}{
			"id": sub.ID, "name": sub.Name, "url": "http://" + s.config.Address() + "/sub/" + sub.ID,
			"urls":       s.subscriptionURLs(sub.ID),
			"fetched_at": e.cache.FetchedAt, "last_attempt": e.lastAttempt, "last_error": e.lastError,
			"cached": len(e.cache.Raw) > 0, "format": e.info.Format, "nodes": e.info.Nodes,
		})
		e.mu.Unlock()
	}
	writeJSON(w, map[string]interface{}{"running": true, "hwid": s.hwid, "port": s.config.Port, "listen_addresses": s.bindings, "subscriptions": list})
}

func (s *Server) subscription(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/sub/")
	e, ok := s.entries[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "raw"
	}
	if format != "raw" && format != "uri" && format != "singbox" {
		http.Error(w, "format must be raw, uri or singbox", 400)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	err := s.refreshLocked(e, false)
	if err != nil && len(e.cache.Raw) == 0 {
		http.Error(w, err.Error(), 502)
		return
	}
	raw := e.cache.Raw
	if err != nil {
		w.Header().Set("Warning", `110 happ-proxy "Serving last successful subscription"`)
		w.Header().Set("X-Happ-Cache", "stale")
	} else {
		w.Header().Set("X-Happ-Cache", "fresh")
	}
	if format != "raw" {
		cached, ok := e.converted[format]
		if !ok {
			ctx, cancel := context.WithTimeout(s.ctx, time.Duration(s.config.TimeoutSeconds)*time.Second)
			converted, err := s.runner.Convert(ctx, raw, format)
			cancel()
			if err == nil {
				var info Inspection
				info, err = Inspect(converted)
				if err == nil && ((format == "singbox" && info.Format != "singbox-json") || (format == "uri" && info.Format != "links")) {
					err = errors.New("hpwnr did not produce the requested format")
				}
			}
			if err != nil {
				http.Error(w, "conversion failed; use the raw endpoint to preserve provider configurations", 502)
				return
			}
			e.converted[format] = converted
			cached = converted
		}
		raw = cached
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if format == "singbox" || (format == "raw" && strings.HasSuffix(e.info.Format, "json")) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.Header().Set("X-Happ-Fetched-At", e.cache.FetchedAt.Format(time.RFC3339))
	w.Header().Set("Content-Length", fmt.Sprint(len(raw)))
	if r.Method != "HEAD" {
		_, _ = w.Write(raw)
	}
}
