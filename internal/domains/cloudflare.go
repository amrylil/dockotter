package domains

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
)

const defaultCloudflareAPIBase = "https://api.cloudflare.com/client/v4"

// CloudflareClient communicates with Cloudflare Tunnel and DNS REST APIs.
type CloudflareClient struct {
	cfg        CloudflareConfig
	baseURL    string
	httpClient *http.Client
}

// NewCloudflareClient constructs a Cloudflare API client using cfg.
func NewCloudflareClient(cfg CloudflareConfig, httpClient *http.Client) (*CloudflareClient, error) {
	if strings.TrimSpace(cfg.APIToken) == "" {
		return nil, errors.New("cloudflare api_token is required")
	}
	if strings.TrimSpace(cfg.AccountID) == "" {
		return nil, errors.New("cloudflare account_id is required")
	}
	if strings.TrimSpace(cfg.TunnelID) == "" {
		return nil, errors.New("cloudflare tunnel_id is required")
	}
	if strings.TrimSpace(cfg.ZoneID) == "" {
		return nil, errors.New("cloudflare zone_id is required")
	}

	base := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if base == "" {
		base = defaultCloudflareAPIBase
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}

	return &CloudflareClient{
		cfg:        cfg,
		baseURL:    base,
		httpClient: httpClient,
	}, nil
}

type cfEnvelope struct {
	Success bool            `json:"success"`
	Errors  []cfAPIError    `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

type cfAPIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cfTunnelInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type cfDNSRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
}

// TestConnection verifies credentials by fetching the configured Cloudflare Tunnel metadata.
func (c *CloudflareClient) TestConnection(ctx context.Context) (string, error) {
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s", url.PathEscape(c.cfg.AccountID), url.PathEscape(c.cfg.TunnelID))
	raw, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}

	var info cfTunnelInfo
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &info)
	}
	if info.Name != "" {
		if info.Status != "" {
			return fmt.Sprintf("Connected to Cloudflare Tunnel %q (status: %s)", info.Name, info.Status), nil
		}
		return fmt.Sprintf("Connected to Cloudflare Tunnel %q", info.Name), nil
	}
	return "Connected to Cloudflare Tunnel API", nil
}

// UpsertDomain adds or updates the hostname in Tunnel ingress rules and ensures a proxied CNAME DNS record exists.
func (c *CloudflareClient) UpsertDomain(ctx context.Context, d *db.Domain) (string, error) {
	if err := c.upsertTunnelIngress(ctx, d.Hostname, d.TargetURL, d.TLSMode); err != nil {
		return "", fmt.Errorf("update tunnel ingress: %w", err)
	}

	dnsID, err := c.upsertCNAME(ctx, d.Hostname)
	if err != nil {
		return "", fmt.Errorf("upsert dns cname record: %w", err)
	}
	return dnsID, nil
}

// RemoveDomain removes hostname from Tunnel ingress rules and deletes its DNS CNAME record if present.
func (c *CloudflareClient) RemoveDomain(ctx context.Context, hostname, dnsRecordID string) error {
	if err := c.removeTunnelIngress(ctx, hostname); err != nil {
		return fmt.Errorf("remove tunnel ingress: %w", err)
	}
	if err := c.deleteCNAME(ctx, hostname, dnsRecordID); err != nil {
		return fmt.Errorf("delete dns cname record: %w", err)
	}
	return nil
}

func (c *CloudflareClient) getTunnelConfig(ctx context.Context) (map[string]any, error) {
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", url.PathEscape(c.cfg.AccountID), url.PathEscape(c.cfg.TunnelID))
	raw, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}

	var wrapper struct {
		Config map[string]any `json:"config"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &wrapper); err != nil {
			return nil, fmt.Errorf("decode tunnel configuration: %w", err)
		}
	}
	if wrapper.Config == nil {
		wrapper.Config = make(map[string]any)
	}
	return wrapper.Config, nil
}

func (c *CloudflareClient) putTunnelConfig(ctx context.Context, cfgMap map[string]any) error {
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", url.PathEscape(c.cfg.AccountID), url.PathEscape(c.cfg.TunnelID))
	_, err := c.doJSON(ctx, http.MethodPut, path, map[string]any{
		"config": cfgMap,
	})
	return err
}

func (c *CloudflareClient) upsertTunnelIngress(ctx context.Context, hostname, targetURL, tlsMode string) error {
	cfgMap, err := c.getTunnelConfig(ctx)
	if err != nil {
		return err
	}

	filtered, catchAll := partitionIngressRules(cfgMap["ingress"], hostname)
	newRule := map[string]any{
		"hostname": hostname,
		"service":  targetURL,
	}
	if strings.HasPrefix(targetURL, "https://") && tlsMode == TLSModeAuto {
		newRule["originRequest"] = map[string]any{
			"noTLSVerify": false,
		}
	}

	updated := make([]any, 0, len(filtered)+2)
	for _, r := range filtered {
		updated = append(updated, r)
	}
	updated = append(updated, newRule, catchAll)
	cfgMap["ingress"] = updated

	return c.putTunnelConfig(ctx, cfgMap)
}

func (c *CloudflareClient) removeTunnelIngress(ctx context.Context, hostname string) error {
	cfgMap, err := c.getTunnelConfig(ctx)
	if err != nil {
		return err
	}

	filtered, catchAll := partitionIngressRules(cfgMap["ingress"], hostname)
	updated := make([]any, 0, len(filtered)+1)
	for _, r := range filtered {
		updated = append(updated, r)
	}
	updated = append(updated, catchAll)
	cfgMap["ingress"] = updated

	return c.putTunnelConfig(ctx, cfgMap)
}

func partitionIngressRules(raw any, excludeHostname string) ([]map[string]any, map[string]any) {
	var hostRules []map[string]any
	var catchAll map[string]any

	if items, ok := raw.([]any); ok {
		for _, item := range items {
			rule, ok := item.(map[string]any)
			if !ok {
				continue
			}
			hn, _ := rule["hostname"].(string)
			hnLower := strings.ToLower(strings.TrimSpace(hn))
			if hnLower == "" {
				catchAll = rule
				continue
			}
			if hnLower == strings.ToLower(strings.TrimSpace(excludeHostname)) {
				continue
			}
			hostRules = append(hostRules, rule)
		}
	}

	if catchAll == nil {
		catchAll = map[string]any{"service": "http_status:404"}
	}
	return hostRules, catchAll
}

func (c *CloudflareClient) lookupCNAME(ctx context.Context, hostname string) (*cfDNSRecord, error) {
	path := fmt.Sprintf(
		"/zones/%s/dns_records?type=CNAME&name=%s",
		url.PathEscape(c.cfg.ZoneID),
		url.QueryEscape(hostname),
	)
	raw, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var records []cfDNSRecord
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &records); err != nil {
			return nil, fmt.Errorf("decode dns records: %w", err)
		}
	}
	if len(records) == 0 {
		return nil, nil
	}
	return &records[0], nil
}

func (c *CloudflareClient) upsertCNAME(ctx context.Context, hostname string) (string, error) {
	existing, err := c.lookupCNAME(ctx, hostname)
	if err != nil {
		return "", err
	}

	payload := map[string]any{
		"type":    "CNAME",
		"name":    hostname,
		"content": c.cfg.TunnelID + ".cfargotunnel.com",
		"proxied": true,
		"ttl":     1,
	}

	var path, method string
	if existing != nil && existing.ID != "" {
		method = http.MethodPut
		path = fmt.Sprintf("/zones/%s/dns_records/%s", url.PathEscape(c.cfg.ZoneID), url.PathEscape(existing.ID))
	} else {
		method = http.MethodPost
		path = fmt.Sprintf("/zones/%s/dns_records", url.PathEscape(c.cfg.ZoneID))
	}

	raw, err := c.doJSON(ctx, method, path, payload)
	if err != nil {
		return "", err
	}

	var saved cfDNSRecord
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &saved)
	}
	if saved.ID != "" {
		return saved.ID, nil
	}
	if existing != nil {
		return existing.ID, nil
	}
	return "", nil
}

func (c *CloudflareClient) deleteCNAME(ctx context.Context, hostname, dnsRecordID string) error {
	targetID := strings.TrimSpace(dnsRecordID)
	if targetID == "" {
		existing, err := c.lookupCNAME(ctx, hostname)
		if err != nil {
			return err
		}
		if existing == nil || existing.ID == "" {
			return nil
		}
		targetID = existing.ID
	}

	path := fmt.Sprintf("/zones/%s/dns_records/%s", url.PathEscape(c.cfg.ZoneID), url.PathEscape(targetID))
	_, err := c.doJSON(ctx, http.MethodDelete, path, nil)
	return err
}

func (c *CloudflareClient) doJSON(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cloudflare api request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("read cloudflare response: %w", err)
	}

	var env cfEnvelope
	if len(respBytes) > 0 {
		_ = json.Unmarshal(respBytes, &env)
	}

	if resp.StatusCode >= 400 || !env.Success {
		if len(env.Errors) > 0 {
			msgs := make([]string, 0, len(env.Errors))
			for _, e := range env.Errors {
				msgs = append(msgs, fmt.Sprintf("[%d] %s", e.Code, e.Message))
			}
			return nil, fmt.Errorf("cloudflare api HTTP %d: %s", resp.StatusCode, strings.Join(msgs, "; "))
		}
		return nil, fmt.Errorf("cloudflare api HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	return env.Result, nil
}
