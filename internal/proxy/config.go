package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

type Config struct {
	Port             int            `json:"port"`
	HPWNR            string         `json:"hpwnr"`
	MachineIDFile    string         `json:"machine_id_file"`
	CacheDir         string         `json:"cache_dir"`
	TTLSeconds       int            `json:"ttl_seconds"`
	TimeoutSeconds   int            `json:"timeout_seconds"`
	UserAgent        string         `json:"user_agent"`
	ListenInterfaces []string       `json:"listen_interfaces,omitempty"`
	Subscriptions    []Subscription `json:"subscriptions"`
}

type Subscription struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	UserAgent string `json:"user_agent,omitempty"`
	Enabled   bool   `json:"enabled"`
}

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var encryptedLink = regexp.MustCompile(`^happ://crypt(?:[2-5])?/\S+$`)

func validSubscriptionURL(value string) bool {
	if encryptedLink.MatchString(value) {
		return true
	}
	if strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.Opaque != "" {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return false
		}
	}
	return true
}

func LoadConfig(path string) (Config, error) {
	var data []byte
	var err error
	if path != "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = exec.Command("ucode", "/usr/share/happ-proxy/config.uc").Output()
	}
	if err != nil {
		return Config{}, errors.New("cannot read configuration")
	}
	var cfg Config
	if json.Unmarshal(data, &cfg) != nil {
		return cfg, errors.New("invalid configuration JSON")
	}
	return cfg, cfg.Validate()
}

func (c *Config) Validate() error {
	if c.Port == 0 {
		c.Port = 8089
	}
	if c.Port < 1024 || c.Port > 65535 {
		return errors.New("port must be between 1024 and 65535")
	}
	if c.HPWNR == "" {
		c.HPWNR = "/usr/bin/hpwnr"
	}
	if c.MachineIDFile == "" {
		c.MachineIDFile = "/etc/machine-id"
	}
	if c.CacheDir == "" {
		c.CacheDir = "/var/cache/happ-proxy"
	}
	if c.TTLSeconds == 0 {
		c.TTLSeconds = 3600
	}
	if c.TimeoutSeconds == 0 {
		c.TimeoutSeconds = 60
	}
	if c.UserAgent == "" {
		c.UserAgent = "Happ/4.8.3"
	}
	if c.TTLSeconds < 60 || c.TTLSeconds > 604800 {
		return errors.New("refresh interval must be 60–604800 seconds")
	}
	if c.TimeoutSeconds < 5 || c.TimeoutSeconds > 300 {
		return errors.New("timeout must be 5–300 seconds")
	}
	if strings.ContainsAny(c.UserAgent, "\r\n") {
		return errors.New("invalid User-Agent")
	}
	for _, name := range c.ListenInterfaces {
		if name == "" || len(name) > 64 || strings.ContainsAny(name, "/\x00\r\n\t ") {
			return errors.New("invalid listen interface name")
		}
	}
	ids := map[string]bool{}
	for i := range c.Subscriptions {
		s := &c.Subscriptions[i]
		s.URL = strings.TrimSpace(s.URL)
		if !validID.MatchString(s.ID) || ids[s.ID] {
			return fmt.Errorf("invalid or duplicate subscription ID at position %d", i+1)
		}
		ids[s.ID] = true
		if s.Enabled && !validSubscriptionURL(s.URL) {
			return fmt.Errorf("subscription %s needs an encrypted happ://crypt URL or a valid https:// URL", s.ID)
		}
		if strings.ContainsAny(s.UserAgent, "\r\n") {
			return errors.New("invalid subscription User-Agent")
		}
	}
	return nil
}

func (c Config) Address() string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)) }

// Bind concrete addresses so a WAN interface is never included accidentally.
// OpenWrt reloads the service when network interface addresses change.
func (c Config) ListenerAddresses() []string {
	addresses := []string{c.Address()}
	seen := map[string]bool{c.Address(): true}
	for _, name := range c.ListenInterfaces {
		iface, err := net.InterfaceByName(name)
		if err != nil || iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip.IsUnspecified() || ip.IsMulticast() {
				continue
			}
			host := ip.String()
			if ip.To4() == nil && ip.IsLinkLocalUnicast() {
				host += "%" + name
			}
			binding := net.JoinHostPort(host, strconv.Itoa(c.Port))
			if !seen[binding] {
				addresses = append(addresses, binding)
				seen[binding] = true
			}
		}
	}
	return addresses
}

func ReadHWID(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("cannot read machine-id; run the installation script")
	}
	id := strings.TrimSpace(string(data))
	if id == "" || len(id) > 256 || strings.ContainsAny(id, "\r\n\t ") {
		return "", errors.New("machine-id must contain one non-empty identifier")
	}
	return id, nil
}
