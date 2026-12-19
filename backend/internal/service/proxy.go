package service

import (
	"net"
	"net/url"
	"strconv"
	"time"
)

const (
	FallbackModeNone   = "none"
	FallbackModeProxy  = "proxy"
	FallbackModeDirect = "direct"
)

type Proxy struct {
	ID             int64
	OwnerUserID    *int64 `json:"-"`
	Name           string
	Protocol       string
	Host           string
	Port           int
	Username       string
	Password       string
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ExpiresAt      *time.Time
	FallbackMode   string
	BackupProxyID  *int64
	ExpiryWarnDays int
	ProxyGroupID   *int64
	ProxyGroupName string
	LatencyMs      *int64
	LatencyStatus  string
	LatencyMessage string
	LatencyChecked *time.Time
}

func (p *Proxy) IsActive() bool {
	return p.Status == StatusActive
}

// IsExpired 报告代理是否已过期（基于 expires_at，与 status 无关）。
func (p *Proxy) IsExpired(now time.Time) bool {
	return p.ExpiresAt != nil && !p.ExpiresAt.After(now)
}

func (p *Proxy) URL() string {
	if p.Protocol == "vless" || p.Protocol == "hysteria2" {
		return (&url.URL{
			Scheme: "socks5h",
			Host:   net.JoinHostPort("127.0.0.1", strconv.Itoa(PrivateProxyRuntimePort(p.ID))),
		}).String()
	}
	u := &url.URL{
		Scheme: p.Protocol,
		Host:   net.JoinHostPort(p.Host, strconv.Itoa(p.Port)),
	}
	if p.Username != "" && p.Password != "" {
		u.User = url.UserPassword(p.Username, p.Password)
	}
	return u.String()
}

const (
	privateProxyRuntimePortBase  = 20000
	privateProxyRuntimePortCount = 40000
)

// privateProxyRuntimePort deterministically maps managed private protocol proxies
// to loopback-only Mihomo listeners. The database migration enforces uniqueness
// within this port range for managed nodes.
func PrivateProxyRuntimePort(proxyID int64) int {
	if proxyID < 1 {
		return 0
	}
	return privateProxyRuntimePortBase + int(proxyID%privateProxyRuntimePortCount)
}

type ProxyWithAccountCount struct {
	Proxy
	AccountCount   int64
	LatencyMs      *int64
	LatencyStatus  string
	LatencyMessage string
	IPAddress      string
	Country        string
	CountryCode    string
	Region         string
	City           string
	QualityStatus  string
	QualityScore   *int
	QualityGrade   string
	QualitySummary string
	QualityChecked *int64
	LatencyChecked *time.Time
}

type ProxyAccountSummary struct {
	ID       int64
	Name     string
	Platform string
	Type     string
	Notes    *string
}
