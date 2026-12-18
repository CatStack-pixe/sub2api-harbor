package handler

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
)

const maxProxySubscriptionBytes = 2 << 20
const maxProxySubscriptionNodes = 500

type privatePoolSubscriptionProxy struct {
	Name     string  `json:"name"`
	Protocol string  `json:"protocol"`
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	Username *string `json:"username,omitempty"`
	Password *string `json:"password,omitempty"`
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
		response.BadRequest(c, "Unable to fetch the subscription. Check the URL and try again.")
		return
	}
	proxies := parsePrivatePoolProxySubscription(body)
	if len(proxies) == 0 {
		response.BadRequest(c, "No supported HTTP, HTTPS, or SOCKS proxy nodes were found")
		return
	}
	if len(proxies) > maxProxySubscriptionNodes {
		response.BadRequest(c, "Too many nodes in subscription")
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, map[string]any{"proxies": proxies})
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

func parsePrivatePoolProxySubscription(body []byte) []privatePoolSubscriptionProxy {
	text := strings.TrimSpace(strings.TrimPrefix(string(body), "\ufeff"))
	if strings.Contains(text, "://") || strings.Contains(text, "proxies:") || strings.HasPrefix(text, "{") {
		return parsePrivatePoolProxyLines(text)
	}
	compact := strings.Join(strings.Fields(text), "")
	for _, encoding := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		decoded, err := encoding.DecodeString(compact)
		if err == nil {
			return parsePrivatePoolProxyLines(strings.TrimSpace(strings.TrimPrefix(string(decoded), "\ufeff")))
		}
	}
	return nil
}

func parsePrivatePoolProxyLines(text string) []privatePoolSubscriptionProxy {
	var proxies []privatePoolSubscriptionProxy
	if strings.Contains(text, "proxies:") || strings.HasPrefix(text, "{") {
		var config struct {
			Proxies []struct {
				Name     string
				Type     string
				Server   string
				Port     int
				Username *string
				Password *string
				TLS      bool
			}
		}
		if yaml.Unmarshal([]byte(text), &config) != nil {
			return nil
		}
		for _, node := range config.Proxies {
			protocol := strings.ToLower(node.Type)
			if node.TLS && protocol == "http" {
				protocol = "https"
			} else if node.TLS && protocol != "https" {
				continue
			}
			proxies = appendSubscriptionProxy(proxies, privatePoolSubscriptionProxy{
				Name: node.Name, Protocol: protocol, Host: node.Server, Port: node.Port,
				Username: node.Username, Password: node.Password,
			})
			if len(proxies) > maxProxySubscriptionNodes {
				break
			}
		}
		return proxies
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || len(line) > 4096 {
			continue
		}
		nodeURL, err := url.Parse(line)
		if err != nil {
			continue
		}
		protocol := strings.ToLower(nodeURL.Scheme)
		port, err := strconv.Atoi(nodeURL.Port())
		host := nodeURL.Hostname()
		if err != nil || (nodeURL.Path != "" && nodeURL.Path != "/") || nodeURL.RawQuery != "" {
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
		proxies = appendSubscriptionProxy(proxies, privatePoolSubscriptionProxy{
			Name: nodeURL.Fragment, Protocol: protocol, Host: host, Port: port,
			Username: usernamePtr, Password: passwordPtr,
		})
		if len(proxies) > maxProxySubscriptionNodes {
			break
		}
	}
	return proxies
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
