package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// Client communicates with the elevated ElevenBox Helper daemon/service over local IPC.
type Client struct {
	overrideBaseURL string
	overrideToken   string
	overrideClient  *http.Client
}

// NewClient constructs a standard platform Helper client.
func NewClient() *Client {
	return &Client{}
}

// NewClientWithEndpoint constructs a Helper client targeting an explicit URL and token (used in tests).
func NewClientWithEndpoint(baseURL, token string) *Client {
	return &Client{
		overrideBaseURL: strings.TrimRight(baseURL, "/"),
		overrideToken:   token,
		overrideClient:  &http.Client{Timeout: 5 * time.Second},
	}
}

// IsInstalled returns true if the privileged Helper service/daemon appears installed on this machine.
func (c *Client) IsInstalled() bool {
	return isHelperInstalled()
}

// IsAvailable probes the Helper service with a short timeout and returns true when authenticated and healthy.
func (c *Client) IsAvailable() bool {
	_, err := c.PingWithTimeout(250 * time.Millisecond)
	return err == nil
}

// AuthenticatedReachable reports whether the Helper socket answers an authenticated ping.
// Protocol version mismatches still count as reachable so emergency stop can proceed.
func (c *Client) AuthenticatedReachable() bool {
	var resp PingResponse
	err := c.doJSON(http.MethodGet, "/v1/ping", nil, &resp, 250*time.Millisecond)
	return err == nil && resp.OK
}

// WaitReady polls Ping until the Helper service answers or timeout expires.
func (c *Client) WaitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		if _, err := c.PingWithTimeout(400 * time.Millisecond); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(250 * time.Millisecond)
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("等待 Helper 服务就绪超时")
}

func (c *Client) Ping() (PingResponse, error) {
	return c.PingWithTimeout(2 * time.Second)
}

func (c *Client) PingWithTimeout(timeout time.Duration) (PingResponse, error) {
	var resp PingResponse
	err := c.doJSON(http.MethodGet, "/v1/ping", nil, &resp, timeout)
	if err == nil && helperPingIncompatible(resp) {
		err = errors.New("TUN 服务版本不匹配，请更新服务")
	}
	return resp, err
}

func helperPingIncompatible(resp PingResponse) bool {
	if !resp.OK || resp.Version != ProtocolVersion {
		return true
	}
	if CoreSHA256 != "" && resp.CoreSHA256 != "" && resp.CoreSHA256 != CoreSHA256 {
		return true
	}
	return false
}

func (c *Client) Start(req StartRequest) (int, error) {
	var resp StartResponse
	if err := c.doJSON(http.MethodPost, "/v1/start", req, &resp, 10*time.Second); err != nil {
		return 0, err
	}
	if !resp.OK || resp.PID <= 0 {
		return 0, errors.New("TUN 服务未返回有效进程")
	}
	return resp.PID, nil
}

func (c *Client) Stop() error {
	var resp StopResponse
	return c.doJSON(http.MethodPost, "/v1/stop", nil, &resp, 6*time.Second)
}

func (c *Client) Status() (StatusResponse, error) {
	var resp StatusResponse
	err := c.doJSON(http.MethodGet, "/v1/status", nil, &resp, 2*time.Second)
	return resp, err
}

func (c *Client) Logs(since int64) (LogsResponse, error) {
	var resp LogsResponse
	err := c.doJSON(http.MethodGet, fmt.Sprintf("/v1/logs?since=%d", since), nil, &resp, 2*time.Second)
	return resp, err
}

func (c *Client) ApplySystemProxy(req SysProxyApplyRequest) error {
	var resp SysProxyResponse
	if err := c.doJSON(http.MethodPost, "/v1/sysproxy/apply", req, &resp, 12*time.Second); err != nil {
		return err
	}
	if !resp.OK {
		if resp.Error != "" {
			return errors.New(resp.Error)
		}
		return errors.New("Helper 未能应用系统代理")
	}
	return nil
}

func (c *Client) RestoreSystemProxy(req SysProxyRestoreRequest) error {
	var resp SysProxyResponse
	if err := c.doJSON(http.MethodPost, "/v1/sysproxy/restore", req, &resp, 12*time.Second); err != nil {
		return err
	}
	if !resp.OK {
		if resp.Error != "" {
			return errors.New(resp.Error)
		}
		return errors.New("Helper 未能还原系统代理")
	}
	return nil
}

func (c *Client) RecoverDNS() error {
	var resp SysProxyResponse
	if err := c.doJSON(http.MethodPost, "/v1/emergency/dns", SysProxyForceClearRequest{}, &resp, 12*time.Second); err != nil {
		return err
	}
	if !resp.OK {
		if resp.Error != "" {
			return errors.New(resp.Error)
		}
		return errors.New("Helper 未能恢复 DNS")
	}
	return nil
}

func (c *Client) ForceClearSystemProxy() error {
	var resp SysProxyResponse
	if err := c.doJSON(http.MethodPost, "/v1/sysproxy/force-clear", SysProxyForceClearRequest{}, &resp, 12*time.Second); err != nil {
		return err
	}
	if !resp.OK {
		if resp.Error != "" {
			return errors.New(resp.Error)
		}
		return errors.New("Helper 未能关闭系统代理")
	}
	return nil
}

func (c *Client) doJSON(method, path string, bodyPayload any, out any, timeout time.Duration) error {
	baseURL, token, httpClient, err := c.resolveTransport(timeout)
	if err != nil {
		return err
	}

	var bodyReader io.Reader
	if bodyPayload != nil {
		raw, err := json.Marshal(bodyPayload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set(TokenHeader, token)
	if bodyPayload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp ErrorResponse
		if json.Unmarshal(respBytes, &errResp) == nil && errResp.Error != "" {
			return errors.New(errResp.Error)
		}
		return fmt.Errorf("Helper 返回状态码 %d", resp.StatusCode)
	}

	if out != nil {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) resolveTransport(timeout time.Duration) (baseURL, token string, client *http.Client, err error) {
	if c.overrideBaseURL != "" {
		return c.overrideBaseURL, c.overrideToken, c.overrideClient, nil
	}

	tokBytes, err := os.ReadFile(helperTokenPath())
	if err != nil {
		return "", "", nil, fmt.Errorf("未读取到 Helper 鉴权凭据: %w", err)
	}
	token = strings.TrimSpace(string(tokBytes))
	if token == "" {
		return "", "", nil, errors.New("Helper 鉴权凭据为空")
	}

	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dialHelper(ctx, token) }}
	return "http://localhost", token, &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
