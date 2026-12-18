package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"gopkg.in/yaml.v3"
)

type privatePoolMihomoRuntime struct {
	db      *sql.DB
	binary  string
	mu      sync.Mutex
	process *exec.Cmd
	done    chan error
	workDir string
}

type privatePoolMihomoNode struct {
	id       int64
	name     string
	protocol string
	port     int
	config   map[string]any
}

func newPrivatePoolMihomoRuntime(db *sql.DB) *privatePoolMihomoRuntime {
	binary := strings.TrimSpace(os.Getenv("MIHOMO_BIN"))
	if binary == "" {
		binary = "/usr/local/bin/mihomo"
	}
	return &privatePoolMihomoRuntime{db: db, binary: binary}
}

func (m *privatePoolMihomoRuntime) Sync(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	nodes, err := m.loadNodes(ctx)
	if err != nil {
		return fmt.Errorf("load private proxy runtime configuration: %w", err)
	}

	if len(nodes) == 0 {
		return m.stopLocked()
	}
	config, err := privatePoolMihomoConfig(nodes)
	if err != nil {
		return err
	}
	encoded, err := yaml.Marshal(config)
	if err != nil {
		return errors.New("encode private proxy runtime configuration")
	}

	if err := m.stopLocked(); err != nil {
		return err
	}
	if m.workDir == "" {
		m.workDir, err = os.MkdirTemp("", "sub2api-mihomo-")
		if err != nil {
			return errors.New("create private proxy runtime directory")
		}
	}
	configPath := filepath.Join(m.workDir, "config.yaml")
	if err := os.WriteFile(configPath, encoded, 0600); err != nil {
		return errors.New("write private proxy runtime configuration")
	}

	cmd := exec.Command(m.binary, "-d", m.workDir, "-f", configPath)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Mihomo core: %w", err)
	}
	m.process = cmd
	m.done = make(chan error, 1)
	go func() {
		m.done <- cmd.Wait()
		close(m.done)
	}()
	if err := m.waitReady(ctx, nodes); err != nil {
		_ = m.stopLocked()
		return err
	}
	return nil
}

func (m *privatePoolMihomoRuntime) loadNodes(ctx context.Context) ([]privatePoolMihomoNode, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id,name,protocol,port,mihomo_config
		FROM proxies
		WHERE mihomo_config IS NOT NULL AND deleted_at IS NULL AND status='active'
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	nodes := make([]privatePoolMihomoNode, 0)
	for rows.Next() {
		var node privatePoolMihomoNode
		var raw []byte
		if err := rows.Scan(&node.id, &node.name, &node.protocol, &node.port, &raw); err != nil {
			return nil, err
		}
		if node.protocol != "vless" && node.protocol != "hysteria2" {
			continue
		}
		if err := json.Unmarshal(raw, &node.config); err != nil {
			return nil, errors.New("invalid stored private proxy configuration")
		}
		nodes = append(nodes, node)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return nodes, nil
}

func privatePoolMihomoConfig(nodes []privatePoolMihomoNode) (map[string]any, error) {
	proxies := make([]map[string]any, 0, len(nodes))
	listeners := make([]map[string]any, 0, len(nodes))
	for _, node := range nodes {
		port := service.PrivateProxyRuntimePort(node.id)
		if port < 1 {
			return nil, errors.New("invalid private proxy runtime port")
		}
		tag := "sub2api-private-" + strconv.FormatInt(node.id, 10)
		proxy := make(map[string]any, len(node.config)+1)
		for key, value := range node.config {
			proxy[key] = value
		}
		proxy["name"] = tag
		proxy["type"] = node.protocol
		proxies = append(proxies, proxy)
		listeners = append(listeners, map[string]any{
			"name":   tag,
			"type":   "socks",
			"listen": "127.0.0.1",
			"port":   port,
			"proxy":  tag,
		})
	}
	return map[string]any{
		"allow-lan":    false,
		"bind-address": "127.0.0.1",
		"ipv6":         false,
		"log-level":    "error",
		"mode":         "rule",
		"proxies":      proxies,
		"listeners":    listeners,
	}, nil
}

func (m *privatePoolMihomoRuntime) waitReady(ctx context.Context, nodes []privatePoolMihomoNode) error {
	deadline := time.NewTimer(12 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		allReady := true
		for _, node := range nodes {
			address := net.JoinHostPort("127.0.0.1", strconv.Itoa(service.PrivateProxyRuntimePort(node.id)))
			conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
			if err != nil {
				allReady = false
				break
			}
			_ = conn.Close()
		}
		if allReady {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("mihomo core startup cancelled")
		case err := <-m.done:
			if err != nil {
				return errors.New("mihomo core exited before its listeners became ready")
			}
			return errors.New("mihomo core exited before its listeners became ready")
		case <-deadline.C:
			return errors.New("mihomo core listeners did not become ready")
		case <-ticker.C:
		}
	}
}

func (m *privatePoolMihomoRuntime) stopLocked() error {
	if m.process == nil {
		return nil
	}
	process := m.process
	m.process = nil
	if process.Process == nil {
		return nil
	}
	_ = process.Process.Kill()
	if m.done != nil {
		select {
		case <-m.done:
		case <-time.After(3 * time.Second):
		}
	}
	m.done = nil
	return nil
}

func (m *privatePoolMihomoRuntime) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.stopLocked(); err != nil {
		return err
	}
	if m.workDir != "" {
		if err := os.RemoveAll(m.workDir); err != nil {
			return err
		}
		m.workDir = ""
	}
	return nil
}
