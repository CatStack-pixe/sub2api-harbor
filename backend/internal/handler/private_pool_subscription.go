package handler

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
)

const maxProxySubscriptionBytes = 2 << 20
const maxProxySubscriptionNodes = 500

type privatePoolSubscriptionProxy struct {
	Name         string         `json:"name"`
	Protocol     string         `json:"protocol"`
	Host         string         `json:"host"`
	Port         int            `json:"port"`
	Username     *string        `json:"username,omitempty"`
	Password     *string        `json:"password,omitempty"`
	MihomoConfig map[string]any `json:"mihomo_config,omitempty"`
	InsecureTLS  bool           `json:"insecure_tls,omitempty"`
}

// PreviewProxySubscription fetches and parses a subscription without persisting its URL or nodes.
func (h *PrivatePoolHandler) PreviewProxySubscription(c *gin.Context) {
	if _, ok := h.owner(c); !ok {
		return
	}
	var input struct {
		URL string `json:"url"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid subscription request")
		return
	}
	if len(input.URL) > 2048 {
		response.BadRequest(c, "Subscription URL is too long")
		return
	}
	raw := strings.TrimSpace(input.URL)
	if _, err := urlvalidator.ValidateHTTPURL(raw, false, urlvalidator.ValidationOptions{}); err != nil {
		response.BadRequest(c, "Subscription URL must be a public HTTPS URL")
		return
	}
	// Preserve escaped paths and trailing slashes in signed subscription URLs.
	subscriptionURL, err := url.Parse(raw)
	if err != nil || subscriptionURL.User != nil || subscriptionURL.Fragment != "" {
		response.BadRequest(c, "Subscription URL is invalid")
		return
	}
	port := subscriptionURL.Port()
	if port != "" && port != "443" {
		response.BadRequest(c, "Subscription URL must use HTTPS port 443")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	body, err := fetchPrivatePoolSubscription(ctx, subscriptionURL)
	if err != nil {
		response.ErrorWithDetails(c, http.StatusBadRequest, "Unable to fetch the subscription. Check the URL and try again.", "SUBSCRIPTION_FETCH_FAILED", nil)
		return
	}
	proxies, skipped := parsePrivatePoolProxySubscription(ctx, body)
	if len(proxies) == 0 {
		response.ErrorWithDetails(c, http.StatusBadRequest, "No supported proxy nodes were found. This importer supports Mihomo VLESS and Hysteria2 nodes, plus HTTP, HTTPS, and SOCKS5 nodes.", "SUBSCRIPTION_NO_SUPPORTED_NODES", map[string]string{"skipped": strconv.Itoa(skipped)})
		return
	}
	if len(proxies) > maxProxySubscriptionNodes {
		response.ErrorWithDetails(c, http.StatusBadRequest, "Too many nodes in subscription", "SUBSCRIPTION_TOO_MANY_NODES", nil)
		return
	}
	protocols := map[string]int{}
	insecureCount := 0
	for _, proxy := range proxies {
		protocols[proxy.Protocol]++
		if proxy.InsecureTLS {
			insecureCount++
		}
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, map[string]any{
		"proxies": proxies, "protocols": protocols, "skipped": skipped,
		"insecure_count": insecureCount,
	})
}

// ImportSubscriptionProxies stores parsed Mihomo nodes and activates the local
// SOCKS listeners only after the complete batch has been committed.
func (h *PrivatePoolHandler) ImportSubscriptionProxies(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var input struct {
		Proxies                []privatePoolSubscriptionProxy `json:"proxies"`
		AcknowledgeInsecureTLS bool                           `json:"acknowledge_insecure_tls"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxProxySubscriptionBytes)
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Proxies) == 0 || len(input.Proxies) > maxProxySubscriptionNodes {
		response.ErrorWithDetails(c, http.StatusBadRequest, "Invalid subscription import request", "SUBSCRIPTION_IMPORT_INVALID", nil)
		return
	}
	for i := range input.Proxies {
		node := &input.Proxies[i]
		node.Name = strings.TrimSpace(node.Name)
		if node.Name == "" || len(node.Name) > 100 || node.Host == "" || len(node.Host) > 255 ||
			node.Port < 1 || node.Port > 65535 {
			response.ErrorWithDetails(c, http.StatusBadRequest, "Subscription contains an invalid managed proxy", "SUBSCRIPTION_IMPORT_INVALID", nil)
			return
		}
		switch node.Protocol {
		case "http", "https", "socks5":
			if node.MihomoConfig != nil || !privatePoolProxyHostAllowed(c.Request.Context(), node.Host) {
				response.BadRequest(c, "Invalid direct proxy")
				return
			}
			continue
		case "vless", "hysteria2":
		default:
			response.BadRequest(c, "Unsupported proxy protocol")
			return
		}
		canonical, insecure, valid := validatePrivateMihomoProxyConfig(node.Protocol, node.MihomoConfig)
		if !valid || canonical["port"] != node.Port || (insecure && !input.AcknowledgeInsecureTLS) {
			response.ErrorWithDetails(c, http.StatusBadRequest, "Subscription proxy settings are invalid or require TLS confirmation", "SUBSCRIPTION_IMPORT_INVALID", nil)
			return
		}
		node.Username, node.Password = nil, nil
		node.MihomoConfig = canonical
		node.InsecureTLS = insecure
	}

	ctx := c.Request.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to import subscription proxies")
		return
	}
	defer func() { _ = tx.Rollback() }()
	createdIDs := make([]int64, 0, len(input.Proxies))
	for _, node := range input.Proxies {
		configJSON, marshalErr := json.Marshal(node.MihomoConfig)
		if marshalErr != nil {
			response.Error(c, http.StatusBadRequest, "Invalid subscription proxy settings")
			return
		}
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO proxies
			(owner_user_id,name,protocol,host,port,status,mihomo_config,username,password)
			VALUES($1,$2,$3,$4,$5,'active',NULLIF($6::jsonb,'null'::jsonb),$7,$8) RETURNING id`,
			owner, node.Name, node.Protocol, node.Host, node.Port, string(configJSON), node.Username, node.Password).Scan(&id)
		if err != nil {
			response.Error(c, http.StatusConflict, "Unable to store subscription proxies")
			return
		}
		createdIDs = append(createdIDs, id)
	}
	if err = enqueuePrivatePoolRebuild(ctx, tx); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private proxy update")
		return
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to import subscription proxies")
		return
	}

	syncCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	err = h.mihomo.Sync(syncCtx)
	cancel()
	if err != nil {
		for _, id := range createdIDs {
			_, _ = h.db.ExecContext(context.Background(),
				`UPDATE proxies SET deleted_at=NOW(),updated_at=NOW()
				 WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL`, id, owner)
		}
		recoverCtx, recoverCancel := context.WithTimeout(context.Background(), 20*time.Second)
		_ = h.mihomo.Sync(recoverCtx)
		recoverCancel()
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "The built-in proxy core could not start these nodes", "SUBSCRIPTION_RUNTIME_UNAVAILABLE", nil)
		return
	}
	response.Success(c, map[string]any{
		"created": len(createdIDs), "reused": 0, "failed": 0,
		"ids": createdIDs,
	})
}

func validatePrivateMihomoProxyConfig(protocol string, source map[string]any) (map[string]any, bool, bool) {
	if source == nil || source["type"] != protocol || (protocol != "vless" && protocol != "hysteria2") {
		return nil, false, false
	}
	allowed := map[string]map[string]bool{
		"vless": {
			"name": true, "type": true, "server": true, "port": true, "uuid": true,
			"network": true, "tls": true, "servername": true, "client-fingerprint": true,
			"reality-opts": true, "flow": true,
		},
		"hysteria2": {
			"name": true, "type": true, "server": true, "port": true, "password": true,
			"sni": true, "skip-cert-verify": true, "obfs": true, "obfs-password": true,
		},
	}
	for key := range source {
		if !allowed[protocol][key] {
			return nil, false, false
		}
	}
	server, _ := source["server"].(string)
	port := subscriptionPort(source["port"])
	name, _ := source["name"].(string)
	if server != strings.TrimSpace(server) || !privatePoolProxyHostAllowed(context.Background(), server) || port < 1 || port > 65535 || len(name) > 100 {
		return nil, false, false
	}
	canonical := make(map[string]any, len(source))
	for key, value := range source {
		canonical[key] = value
	}
	canonical["server"] = server
	canonical["port"] = port
	canonical["name"] = name
	if protocol == "vless" {
		uuid, _ := source["uuid"].(string)
		if !validSubscriptionUUID(uuid) {
			return nil, false, false
		}
		if network, exists := source["network"]; exists && network != "tcp" {
			return nil, false, false
		}
		if tls, exists := source["tls"]; exists {
			if _, valid := tls.(bool); !valid {
				return nil, false, false
			}
		}
		for _, key := range []string{"servername", "client-fingerprint", "flow"} {
			if value, exists := source[key]; exists {
				text, valid := value.(string)
				if !valid || len(text) > 255 {
					return nil, false, false
				}
			}
		}
		if reality, exists := source["reality-opts"]; exists {
			fields, valid := reality.(map[string]any)
			if !valid {
				return nil, false, false
			}
			for key := range fields {
				if key != "public-key" && key != "short-id" {
					return nil, false, false
				}
			}
			publicKey, valid := fields["public-key"].(string)
			decoded, err := base64.RawURLEncoding.DecodeString(publicKey)
			if !valid || err != nil || len(decoded) != 32 {
				return nil, false, false
			}
			if shortID, exists := fields["short-id"]; exists {
				text, isString := shortID.(string)
				if _, err := hex.DecodeString(text); !isString || len(text) > 16 || err != nil {
					return nil, false, false
				}
			}
			if canonical["client-fingerprint"] == nil {
				canonical["client-fingerprint"] = "chrome"
			}
			if flow, _ := source["flow"].(string); flow != "" && flow != "xtls-rprx-vision" {
				return nil, false, false
			}
			tls, _ := source["tls"].(bool)
			serverName, _ := source["servername"].(string)
			if !tls || serverName == "" {
				return nil, false, false
			}
		}
		return canonical, false, true
	}
	password, _ := source["password"].(string)
	if password == "" || len(password) > 1024 {
		return nil, false, false
	}
	insecure := false
	if value, exists := source["skip-cert-verify"]; exists {
		var valid bool
		insecure, valid = value.(bool)
		if !valid {
			return nil, false, false
		}
	}
	for _, key := range []string{"sni", "obfs", "obfs-password"} {
		if value, exists := source[key]; exists {
			text, valid := value.(string)
			if !valid || len(text) > 1024 {
				return nil, false, false
			}
			if key == "obfs" && text != "salamander" {
				return nil, false, false
			}
		}
	}
	return canonical, insecure, true
}

func validSubscriptionUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	raw, err := hex.DecodeString(strings.ReplaceAll(value, "-", ""))
	return err == nil && len(raw) == 16
}

func fetchPrivatePoolSubscription(ctx context.Context, subscriptionURL *url.URL) ([]byte, error) {
	transport := &http.Transport{
		Proxy:                  nil,
		MaxResponseHeaderBytes: 64 << 10,
		ResponseHeaderTimeout:  8 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil || port != "443" {
				return nil, errors.New("invalid subscription destination")
			}
			ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, errors.New("subscription host lookup failed")
			}
			for _, ip := range ips {
				// Limit IPv6 to native global addresses. Exclude transition and special-purpose
				// ranges that can tunnel traffic or are not ordinary public destinations.
				if ip.To4() == nil {
					if ip[0]&0xe0 != 0x20 ||
						(ip[0] == 0x20 && ip[1] == 0x02) ||
						(ip[0] == 0x20 && ip[1] == 0x01 && ip[2]&0xfe == 0) {
						return nil, errors.New("unsupported subscription address")
					}
				}
				if !privatePoolProxyHostAllowed(ctx, ip.String()) {
					return nil, errors.New("subscription host resolved to a blocked address")
				}
			}
			dialer := net.Dialer{Timeout: 5 * time.Second}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	current := subscriptionURL
	for redirect := 0; redirect <= 3; redirect++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "text/plain, application/octet-stream, */*")
		req.Header.Set("User-Agent", "Sub2API-Subscription-Import")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			location := resp.Header.Get("Location")
			_ = resp.Body.Close()
			if redirect == 3 || location == "" {
				return nil, errors.New("subscription redirect limit reached")
			}
			next, err := current.Parse(location)
			if err != nil || next.User != nil || next.Fragment != "" {
				return nil, errors.New("invalid subscription redirect")
			}
			_, err = urlvalidator.ValidateHTTPURL(next.String(), false, urlvalidator.ValidationOptions{})
			if err != nil || (next.Port() != "" && next.Port() != "443") {
				return nil, errors.New("invalid subscription redirect")
			}
			current = next
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			return nil, errors.New("subscription request failed")
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxProxySubscriptionBytes+1))
		_ = resp.Body.Close()
		if err != nil || len(body) > maxProxySubscriptionBytes {
			return nil, errors.New("subscription response is too large")
		}
		return body, nil
	}
	return nil, errors.New("subscription redirect limit reached")
}

func parsePrivatePoolProxySubscription(ctx context.Context, body []byte) ([]privatePoolSubscriptionProxy, int) {
	text := strings.TrimSpace(strings.TrimPrefix(string(body), "\ufeff"))
	if strings.Contains(text, "://") || strings.Contains(text, "proxies:") || strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		proxies, skipped := parsePrivatePoolProxyLines(ctx, text)
		if len(proxies) > 0 || skipped > 0 {
			return proxies, skipped
		}
	}
	compact := strings.Join(strings.Fields(text), "")
	for _, encoding := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		decoded, err := encoding.DecodeString(compact)
		if err == nil {
			candidate, skipped := parsePrivatePoolProxyLines(ctx, strings.TrimSpace(strings.TrimPrefix(string(decoded), "\ufeff")))
			if len(candidate) > 0 || skipped > 0 {
				return candidate, skipped
			}
		}
	}
	return nil, 0
}

func parsePrivatePoolProxyLines(ctx context.Context, text string) ([]privatePoolSubscriptionProxy, int) {
	var proxies []privatePoolSubscriptionProxy
	skipped := 0
	if strings.Contains(text, "proxies:") || strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		var config struct {
			Proxies []map[string]any `yaml:"proxies"`
		}
		decodeErr := yaml.Unmarshal([]byte(text), &config)
		if decodeErr != nil || len(config.Proxies) == 0 {
			var nodes []map[string]any
			if yaml.Unmarshal([]byte(text), &nodes) == nil {
				config.Proxies = nodes
			}
		}
		if len(config.Proxies) == 0 {
			return nil, 0
		}
		if len(config.Proxies) > maxProxySubscriptionNodes {
			return make([]privatePoolSubscriptionProxy, maxProxySubscriptionNodes+1), 0
		}
		for _, node := range config.Proxies {
			parsed, ok := parseMihomoSubscriptionNode(ctx, node)
			if !ok {
				skipped++
				continue
			}
			proxies = append(proxies, parsed)
			if len(proxies) > maxProxySubscriptionNodes {
				break
			}
		}
		return proxies, skipped
	}
	for line := range strings.Lines(text) {
		if len(proxies) > maxProxySubscriptionNodes || ctx.Err() != nil {
			break
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || len(line) > 4096 {
			continue
		}
		nodeURL, err := url.Parse(line)
		if err != nil {
			skipped++
			continue
		}
		protocol := strings.ToLower(nodeURL.Scheme)
		port, err := strconv.Atoi(nodeURL.Port())
		host := nodeURL.Hostname()
		if err != nil || host == "" || port < 1 || port > 65535 {
			skipped++
			continue
		}
		if protocol == "vless" || protocol == "hysteria2" || protocol == "hy2" {
			parsed, ok := parseMihomoSubscriptionURI(ctx, nodeURL)
			if !ok {
				skipped++
				continue
			}
			proxies = append(proxies, parsed)
			continue
		}
		if (protocol != "http" && protocol != "https" && protocol != "socks5" && protocol != "socks5h") || (nodeURL.Path != "" && nodeURL.Path != "/") || nodeURL.RawQuery != "" {
			skipped++
			continue
		}
		resolved, ok := resolveSubscriptionNodeHost(ctx, host)
		if !ok {
			skipped++
			continue
		}
		var usernamePtr, passwordPtr *string
		if nodeURL.User != nil {
			username := nodeURL.User.Username()
			if username != "" {
				usernamePtr = &username
			}
			if password, ok := nodeURL.User.Password(); ok && password != "" {
				passwordPtr = &password
			}
		}
		before := len(proxies)
		proxies = appendSubscriptionProxy(proxies, privatePoolSubscriptionProxy{
			Name: nodeURL.Fragment, Protocol: protocol, Host: resolved, Port: port,
			Username: usernamePtr, Password: passwordPtr,
		})
		if len(proxies) == before {
			skipped++
		}
		if len(proxies) > maxProxySubscriptionNodes {
			break
		}
	}
	return proxies, skipped
}

func appendSubscriptionProxy(nodes []privatePoolSubscriptionProxy, node privatePoolSubscriptionProxy) []privatePoolSubscriptionProxy {
	switch node.Protocol {
	case "socks5h":
		node.Protocol = "socks5"
	case "http", "https", "socks5":
	default:
		return nodes
	}
	if node.Port < 1 || node.Port > 65535 || !privatePoolProxyHostAllowed(context.Background(), node.Host) {
		return nodes
	}
	node.Name = strings.TrimSpace(node.Name)
	if node.Name == "" || len(node.Name) > 100 {
		node.Name = net.JoinHostPort(node.Host, strconv.Itoa(node.Port))
	}
	return append(nodes, node)
}

func parseMihomoSubscriptionNode(ctx context.Context, node map[string]any) (privatePoolSubscriptionProxy, bool) {
	protocol, _ := node["type"].(string)
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	if protocol != "http" && protocol != "https" && protocol != "socks5" && protocol != "vless" && protocol != "hysteria2" {
		return privatePoolSubscriptionProxy{}, false
	}
	name, _ := node["name"].(string)
	host, _ := node["server"].(string)
	port := subscriptionPort(node["port"])
	resolved, ok := resolveSubscriptionNodeHost(ctx, host)
	if !ok || port < 1 || port > 65535 {
		return privatePoolSubscriptionProxy{}, false
	}
	name = subscriptionName(name, host, port)
	if protocol == "http" || protocol == "https" || protocol == "socks5" {
		if tls, _ := node["tls"].(bool); tls && protocol == "http" {
			protocol = "https"
		}
		username, _ := node["username"].(string)
		password, _ := node["password"].(string)
		var usernamePtr, passwordPtr *string
		if username != "" {
			usernamePtr = &username
		}
		if password != "" {
			passwordPtr = &password
		}
		return privatePoolSubscriptionProxy{
			Name: name, Protocol: protocol, Host: resolved, Port: port,
			Username: usernamePtr, Password: passwordPtr,
		}, true
	}
	if protocol != "vless" && protocol != "hysteria2" {
		return privatePoolSubscriptionProxy{}, false
	}
	config := cloneSubscriptionConfig(node)
	delete(config, "udp")
	config["name"] = strings.TrimSpace(name)
	config["server"] = resolved
	config["port"] = port
	config["type"] = protocol
	if config["name"] == "" {
		config["name"] = net.JoinHostPort(host, strconv.Itoa(port))
	}
	if protocol == "hysteria2" {
		if config["sni"] == nil {
			config["sni"] = host
		}
		canonical, insecure, valid := validatePrivateMihomoProxyConfig(protocol, config)
		if !valid {
			return privatePoolSubscriptionProxy{}, false
		}
		return privatePoolSubscriptionProxy{
			Name: name, Protocol: protocol, Host: host, Port: port,
			MihomoConfig: canonical, InsecureTLS: insecure,
		}, true
	}
	if tls, _ := config["tls"].(bool); tls {
		if config["servername"] == nil {
			config["servername"] = host
		}
	}
	canonical, _, valid := validatePrivateMihomoProxyConfig(protocol, config)
	if !valid {
		return privatePoolSubscriptionProxy{}, false
	}
	return privatePoolSubscriptionProxy{
		Name: name, Protocol: protocol, Host: host, Port: port, MihomoConfig: canonical,
	}, true
}

func parseMihomoSubscriptionURI(ctx context.Context, nodeURL *url.URL) (privatePoolSubscriptionProxy, bool) {
	protocol := strings.ToLower(nodeURL.Scheme)
	if protocol == "hy2" {
		protocol = "hysteria2"
	}
	host := nodeURL.Hostname()
	port, err := strconv.Atoi(nodeURL.Port())
	if err != nil || port < 1 || port > 65535 {
		return privatePoolSubscriptionProxy{}, false
	}
	resolved, ok := resolveSubscriptionNodeHost(ctx, host)
	if !ok {
		return privatePoolSubscriptionProxy{}, false
	}
	query := nodeURL.Query()
	name := subscriptionName(nodeURL.Fragment, host, port)
	config := map[string]any{
		"name": name, "type": protocol, "server": resolved, "port": port,
	}
	insecure := false
	switch protocol {
	case "vless":
		if nodeURL.User == nil {
			return privatePoolSubscriptionProxy{}, false
		}
		uuid := nodeURL.User.Username()
		if !validSubscriptionUUID(uuid) {
			return privatePoolSubscriptionProxy{}, false
		}
		security := strings.ToLower(query.Get("security"))
		if security != "reality" && security != "tls" && security != "none" && security != "" {
			return privatePoolSubscriptionProxy{}, false
		}
		if network := query.Get("type"); network != "" {
			if network != "tcp" {
				return privatePoolSubscriptionProxy{}, false
			}
			config["network"] = network
		}
		config["uuid"] = uuid
		if flow := query.Get("flow"); flow != "" {
			config["flow"] = flow
		}
		if security != "none" {
			config["tls"] = true
			serverName := query.Get("sni")
			if serverName == "" {
				serverName = host
			}
			config["servername"] = serverName
			if fingerprint := query.Get("fp"); fingerprint != "" {
				config["client-fingerprint"] = fingerprint
			}
			if security == "reality" {
				publicKey := query.Get("pbk")
				if publicKey == "" || serverName == "" {
					return privatePoolSubscriptionProxy{}, false
				}
				reality := map[string]any{"public-key": publicKey}
				if shortID := query.Get("sid"); shortID != "" {
					reality["short-id"] = shortID
				}
				config["reality-opts"] = reality
			}
		}
	case "hysteria2":
		if nodeURL.User == nil {
			return privatePoolSubscriptionProxy{}, false
		}
		password := nodeURL.User.Username()
		if value, hasPassword := nodeURL.User.Password(); hasPassword {
			password += ":" + value
		}
		if password == "" || len(password) > 1024 {
			return privatePoolSubscriptionProxy{}, false
		}
		config["password"] = password
		serverName := query.Get("sni")
		if serverName == "" {
			serverName = host
		}
		config["sni"] = serverName
		insecure = query.Get("insecure") == "1" || strings.EqualFold(query.Get("insecure"), "true")
		if insecure {
			config["skip-cert-verify"] = true
		}
		if obfs := query.Get("obfs"); obfs != "" {
			config["obfs"] = obfs
		}
		if obfsPassword := query.Get("obfs-password"); obfsPassword != "" {
			config["obfs-password"] = obfsPassword
		}
	default:
		return privatePoolSubscriptionProxy{}, false
	}
	canonical, insecure, valid := validatePrivateMihomoProxyConfig(protocol, config)
	return privatePoolSubscriptionProxy{
		Name: name, Protocol: protocol, Host: host, Port: port,
		MihomoConfig: canonical, InsecureTLS: insecure,
	}, valid
}

func subscriptionName(name, host string, port int) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = net.JoinHostPort(host, strconv.Itoa(port))
	}
	for len(name) > 100 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name
}

func subscriptionPort(value any) int {
	switch port := value.(type) {
	case int:
		return port
	case int64:
		return int(port)
	case uint64:
		return int(port)
	case float64:
		if float64(int(port)) != port {
			return 0
		}
		return int(port)
	case string:
		parsed, _ := strconv.Atoi(port)
		return parsed
	default:
		return 0
	}
}

func cloneSubscriptionConfig(source map[string]any) map[string]any {
	result := make(map[string]any, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func resolveSubscriptionNodeHost(ctx context.Context, host string) (string, bool) {
	host = strings.TrimSpace(strings.TrimSuffix(host, "."))
	if privatePoolProxyHostAllowed(ctx, host) {
		return host, true
	}
	if net.ParseIP(host) != nil || host == "" {
		return "", false
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return "", false
	}
	for _, ip := range ips {
		if !privatePoolProxyHostAllowed(ctx, ip.String()) {
			return "", false
		}
	}
	for _, ip := range ips {
		if ip.To4() != nil {
			return ip.String(), true
		}
	}
	return ips[0].String(), true
}
