package proxy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// Inspection detects provider restriction/dummy profiles, not just valid JSON.
// It intentionally leaves the original payload and all Xray settings intact.
type Inspection struct {
	Format string `json:"format"`
	Nodes  int    `json:"nodes"`
}

func realEndpoint(host string, port int) bool {
	return host != "" && host != "0.0.0.0" && host != "::" && host != "127.0.0.1" && host != "localhost" && port > 1 && port <= 65535
}

func Inspect(raw []byte) (Inspection, error) {
	data := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	if len(data) == 0 {
		return Inspection{}, errors.New("provider returned an empty subscription")
	}
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err := encoding.DecodeString(strings.Join(strings.Fields(string(data)), ""))
		if err == nil && (bytes.Contains(decoded, []byte("://")) || bytes.HasPrefix(bytes.TrimSpace(decoded), []byte("[")) || bytes.HasPrefix(bytes.TrimSpace(decoded), []byte("{"))) {
			data = bytes.TrimSpace(decoded)
			break
		}
	}
	info := Inspection{}
	if data[0] == '[' || data[0] == '{' {
		var value interface{}
		if json.Unmarshal(data, &value) != nil {
			return info, errors.New("provider returned invalid JSON")
		}
		profiles, ok := value.([]interface{})
		if !ok {
			profiles = []interface{}{value}
		}
		info.Format = "xray-json"
		for _, p := range profiles {
			profile, _ := p.(map[string]interface{})
			outbounds, _ := profile["outbounds"].([]interface{})
			for _, o := range outbounds {
				outbound, _ := o.(map[string]interface{})
				if outbound["type"] != nil {
					info.Format = "singbox-json"
					host, _ := outbound["server"].(string)
					port, _ := outbound["server_port"].(float64)
					if realEndpoint(host, int(port)) {
						info.Nodes++
					}
					continue
				}
				settings, _ := outbound["settings"].(map[string]interface{})
				switch outbound["protocol"] {
				case "vless", "vmess":
					targets, _ := settings["vnext"].([]interface{})
					info.Nodes += countTargets(targets)
				case "trojan", "shadowsocks", "socks", "http":
					targets, _ := settings["servers"].([]interface{})
					info.Nodes += countTargets(targets)
				case "hysteria", "hysteria2":
					info.Nodes += countTargets([]interface{}{settings})
				}
			}
		}
	} else {
		info.Format = "links"
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "happ://") {
				continue
			}
			u, err := url.Parse(line)
			if err != nil {
				continue
			}
			switch u.Scheme {
			case "vless", "trojan", "hysteria2", "hy2", "tuic", "socks", "socks5", "anytls":
				port, _ := strconv.Atoi(u.Port())
				if realEndpoint(u.Hostname(), port) {
					info.Nodes++
				}
			case "vmess":
				payload := strings.TrimPrefix(line, "vmess://")
				b, err := base64.StdEncoding.DecodeString(payload + strings.Repeat("=", (4-len(payload)%4)%4))
				var node map[string]interface{}
				if err == nil && json.Unmarshal(b, &node) == nil {
					host, _ := node["add"].(string)
					var port int
					switch v := node["port"].(type) {
					case string:
						port, _ = strconv.Atoi(v)
					case float64:
						port = int(v)
					}
					if realEndpoint(host, port) {
						info.Nodes++
					}
				}
			case "ss":
				// SIP002 keeps the endpoint outside Base64; legacy SS encodes it all.
				if !strings.Contains(u.Host, "@") && u.Port() == "" {
					payload := strings.Split(strings.TrimPrefix(line, "ss://"), "#")[0]
					if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(payload, "=")); err == nil {
						u, _ = url.Parse("ss://" + string(b))
					}
				}
				if u != nil {
					port, _ := strconv.Atoi(u.Port())
					if realEndpoint(u.Hostname(), port) {
						info.Nodes++
					}
				}
			}
		}
	}
	if info.Nodes == 0 {
		return info, errors.New("no usable servers; provider may require a registered HWID or reject this client")
	}
	return info, nil
}

func countTargets(targets []interface{}) int {
	count := 0
	for _, target := range targets {
		t, _ := target.(map[string]interface{})
		host, _ := t["address"].(string)
		port, _ := t["port"].(float64)
		if realEndpoint(host, int(port)) {
			count++
		}
	}
	return count
}
