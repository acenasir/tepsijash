// Package dockerx is a deliberately thin client for the Docker Engine API.
// We need eight operations (pull, create, start, stop, remove, inspect,
// volume create/remove), so we speak the versioned HTTP API directly rather
// than importing the full Docker SDK dependency tree. Any machine exposing a
// Docker socket — local unix socket or remote TCP with mutual TLS — can be a
// worker node, which is exactly the "no cloud lock-in" property we want.
package dockerx

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// apiVersion is the minimum Engine API version we rely on (Docker 19.03+).
const apiVersion = "v1.40"

type Client struct {
	http *http.Client
	// base is the URL prefix requests are sent to. For unix sockets this is
	// a placeholder host consumed by the custom dialer.
	base string
}

// TLSFiles points at a PEM CA, client cert, and client key for mutual-TLS
// connections to remote Docker daemons (the standard dockerd --tlsverify
// setup). All three must be set for tcp:// hosts.
type TLSFiles struct {
	CA, Cert, Key string
}

// New connects to a Docker daemon. host is either "unix:///var/run/docker.sock"
// or "tcp://10.0.0.5:2376". tlsFiles may be nil for unix sockets.
func New(host string, tlsFiles *TLSFiles) (*Client, error) {
	u, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("parse docker host %q: %w", host, err)
	}
	switch u.Scheme {
	case "unix":
		path := u.Path
		transport := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", path)
			},
		}
		return &Client{
			http: &http.Client{Transport: transport, Timeout: 5 * time.Minute},
			base: "http://docker/" + apiVersion,
		}, nil
	case "tcp":
		if tlsFiles == nil {
			return nil, fmt.Errorf("refusing plaintext tcp docker host %q: mutual TLS is required for remote nodes", host)
		}
		tlsCfg, err := loadTLS(tlsFiles)
		if err != nil {
			return nil, err
		}
		transport := &http.Transport{TLSClientConfig: tlsCfg}
		return &Client{
			http: &http.Client{Transport: transport, Timeout: 5 * time.Minute},
			base: "https://" + u.Host + "/" + apiVersion,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported docker host scheme %q", u.Scheme)
	}
}

func loadTLS(f *TLSFiles) (*tls.Config, error) {
	caPEM, err := os.ReadFile(f.CA)
	if err != nil {
		return nil, fmt.Errorf("read docker CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("docker CA %s contains no certificates", f.CA)
	}
	cert, err := tls.LoadX509KeyPair(f.Cert, f.Key)
	if err != nil {
		return nil, fmt.Errorf("load docker client cert: %w", err)
	}
	return &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, nil
}

// apiError is Docker's standard error envelope.
type apiError struct {
	Message string `json:"message"`
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e apiError
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if json.Unmarshal(raw, &e) != nil || e.Message == "" {
			e.Message = strings.TrimSpace(string(raw))
		}
		return fmt.Errorf("docker %s %s: %s (%d)", method, path, e.Message, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	// Drain streaming endpoints (e.g. image pull progress) so the daemon
	// finishes the operation before we return.
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// Ping reports whether the daemon is reachable.
func (c *Client) Ping(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/_ping", nil, nil)
}

// PullImage pulls ref (e.g. "ghcr.io/org/app:latest"), blocking until done.
func (c *Client) PullImage(ctx context.Context, ref string) error {
	return c.do(ctx, http.MethodPost, "/images/create?fromImage="+url.QueryEscape(ref), nil, nil)
}

// CreateVolume creates a named volume; creating an existing volume is a no-op
// on the daemon side, which makes reprovisioning idempotent.
func (c *Client) CreateVolume(ctx context.Context, name string, labels map[string]string) error {
	body := map[string]any{"Name": name, "Labels": labels}
	return c.do(ctx, http.MethodPost, "/volumes/create", body, nil)
}

func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodDelete, "/volumes/"+url.PathEscape(name), nil, nil)
}

// ContainerSpec is the subset of container configuration we provision with.
type ContainerSpec struct {
	Name       string
	Image      string
	Entrypoint []string // nil keeps the image default
	Cmd        []string // nil keeps the image default
	Env        []string
	Labels     map[string]string
	Binds      []string // raw bind specs, e.g. "vol:/data" or "vol:/data:ro"
	// PublishPort exposes this container TCP port on a random host port
	// (read back with ContainerHostPort). 0 = no published ports.
	PublishPort int
	NanoCPUs    int64  // 1e9 = one core; 0 = unlimited
	MemoryB     int64  // 0 = unlimited
	Network     string // docker network to attach; "" = default bridge
	Restart     string // restart policy name; "" = no
	Tty         bool
}

// CreateContainer creates (but does not start) a container and returns its ID.
func (c *Client) CreateContainer(ctx context.Context, spec ContainerSpec) (string, error) {
	hostConfig := map[string]any{
		"Binds":       spec.Binds,
		"NanoCpus":    spec.NanoCPUs,
		"Memory":      spec.MemoryB,
		"SecurityOpt": []string{"no-new-privileges"},
		"CapDrop":     []string{"NET_RAW"},
		"PidsLimit":   2048,
	}
	if spec.Restart != "" {
		hostConfig["RestartPolicy"] = map[string]any{"Name": spec.Restart}
	}
	if spec.Network != "" {
		hostConfig["NetworkMode"] = spec.Network
	}
	body := map[string]any{
		"Image":      spec.Image,
		"Env":        spec.Env,
		"Labels":     spec.Labels,
		"Tty":        spec.Tty,
		"HostConfig": hostConfig,
	}
	if spec.PublishPort > 0 {
		portKey := fmt.Sprintf("%d/tcp", spec.PublishPort)
		body["ExposedPorts"] = map[string]any{portKey: map[string]any{}}
		// Empty HostPort lets the daemon assign a free ephemeral port.
		hostConfig["PortBindings"] = map[string]any{portKey: []map[string]string{{"HostPort": ""}}}
	}
	if spec.Entrypoint != nil {
		body["Entrypoint"] = spec.Entrypoint
	}
	if spec.Cmd != nil {
		body["Cmd"] = spec.Cmd
	}
	var out struct {
		ID string `json:"Id"`
	}
	err := c.do(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(spec.Name), body, &out)
	return out.ID, err
}

// WaitContainer blocks until the container exits and returns its exit code.
func (c *Client) WaitContainer(ctx context.Context, id string) (int, error) {
	var out struct {
		StatusCode int `json:"StatusCode"`
	}
	err := c.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/wait", nil, &out)
	return out.StatusCode, err
}

// ContainerLogs returns the tail of a TTY container's combined output.
// Only valid for containers created with Tty: true (raw stream framing).
func (c *Client) ContainerLogs(ctx context.Context, id string, tailLines int) (string, error) {
	path := fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1&tail=%d", url.PathEscape(id), tailLines)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("docker logs %s: %s (%d)", id, strings.TrimSpace(string(raw)), resp.StatusCode)
	}
	return string(raw), nil
}

func (c *Client) StartContainer(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil, nil)
}

// StopContainer stops with a grace period so the app can flush state.
func (c *Client) StopContainer(ctx context.Context, id string, grace time.Duration) error {
	secs := int(grace.Seconds())
	return c.do(ctx, http.MethodPost,
		fmt.Sprintf("/containers/%s/stop?t=%d", url.PathEscape(id), secs), nil, nil)
}

func (c *Client) RemoveContainer(ctx context.Context, id string, force bool) error {
	return c.do(ctx, http.MethodDelete,
		fmt.Sprintf("/containers/%s?force=%t", url.PathEscape(id), force), nil, nil)
}

// ContainerState holds the fields of inspect output we care about.
type ContainerState struct {
	Running bool   `json:"Running"`
	Status  string `json:"Status"`
}

func (c *Client) InspectContainer(ctx context.Context, id string) (*ContainerState, error) {
	var out struct {
		State ContainerState `json:"State"`
	}
	err := c.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &out)
	if err != nil {
		return nil, err
	}
	return &out.State, nil
}

// ContainerHostPort returns the host port that containerPort/tcp was
// published to, once the container is running.
func (c *Client) ContainerHostPort(ctx context.Context, id string, containerPort int) (int, error) {
	var out struct {
		NetworkSettings struct {
			Ports map[string][]struct {
				HostPort string `json:"HostPort"`
			} `json:"Ports"`
		} `json:"NetworkSettings"`
	}
	if err := c.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &out); err != nil {
		return 0, err
	}
	bindings := out.NetworkSettings.Ports[fmt.Sprintf("%d/tcp", containerPort)]
	for _, b := range bindings {
		var port int
		if _, err := fmt.Sscanf(b.HostPort, "%d", &port); err == nil && port > 0 {
			return port, nil
		}
	}
	return 0, fmt.Errorf("container %s has no host binding for port %d/tcp", id, containerPort)
}

// UpdateContainer changes resource limits in place (tier resize without
// touching the volume).
func (c *Client) UpdateContainer(ctx context.Context, id string, nanoCPUs, memoryB int64) error {
	body := map[string]any{"NanoCpus": nanoCPUs, "Memory": memoryB}
	return c.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/update", body, nil)
}
