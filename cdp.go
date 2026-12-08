package wvfallback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// cdpBackend launches a Chromium-based browser in a visible window backed by an
// isolated profile, then talks to it over the DevTools protocol.
type cdpBackend struct {
	opts       Options
	browser    string
	dataDir    string
	ownDataDir bool

	proc   *browserProcess
	client *cdpClient

	terminating atomic.Bool
	cleanupOnce sync.Once
}

func newCDPBackend(opts Options) (backend, error) {
	browser, err := findBrowser(opts.BrowserPath)
	if err != nil {
		return nil, err
	}

	dataDir, ownDataDir, err := prepareDataDir(opts.DataDir)
	if err != nil {
		return nil, fmt.Errorf("wvfallback: prepare browser profile: %w", err)
	}
	cleanupProfile := func() {
		if ownDataDir && !opts.KeepDataDir {
			_ = os.RemoveAll(dataDir)
		}
	}
	success := false
	defer func() {
		if !success {
			cleanupProfile()
		}
	}()

	portFile := filepath.Join(dataDir, "DevToolsActivePort")
	if err := os.Remove(portFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("wvfallback: remove stale DevToolsActivePort: %w", err)
	}

	args := buildBrowserArgs(opts, dataDir)
	proc, err := startBrowserProcess(browser, args)
	if err != nil {
		return nil, browserStartError(browser, err, "")
	}

	fail := func(err error) (backend, error) {
		terminateAndWait(proc, 3*time.Second)
		return nil, err
	}

	port, err := waitForDevToolsPort(proc, portFile, opts.StartTimeout)
	if err != nil {
		return fail(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), opts.StartTimeout)
	defer cancel()
	wsURL, err := waitForPageTarget(ctx, proc, port, opts.URL)
	if err != nil {
		return fail(err)
	}

	client, err := dialCDP(ctx, wsURL)
	if err != nil {
		return fail(browserEndpointError(browser, err, proc.logs.String()))
	}

	success = true
	return &cdpBackend{
		opts:       opts,
		browser:    browser,
		dataDir:    dataDir,
		ownDataDir: ownDataDir,
		proc:       proc,
		client:     client,
	}, nil
}

func (b *cdpBackend) name() Backend { return BackendCDP }

func (b *cdpBackend) run() error {
	err := <-b.proc.waitCh
	b.cleanup()

	if b.terminating.Load() || err == nil {
		return nil
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return withBrowserLogs(
		fmt.Errorf("%w %q: %v", ErrBrowserExit, b.browser, err),
		b.proc.logs.String(),
	)
}

func (b *cdpBackend) eval(ctx context.Context, script string) error {
	var result struct {
		Result struct {
			Type        string          `json:"type"`
			Subtype     string          `json:"subtype"`
			Description string          `json:"description"`
			Value       json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}

	err := b.client.call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    script,
		"awaitPromise":  true,
		"returnByValue": true,
		"userGesture":   true,
	}, &result)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrJSEval, err)
	}

	if details := result.ExceptionDetails; details != nil {
		msg := details.Text
		if details.Exception != nil && details.Exception.Description != "" {
			msg = details.Exception.Description
		}
		if msg == "" {
			msg = "unknown JavaScript error"
		}
		return fmt.Errorf("%w: %s", ErrJSEval, msg)
	}
	return nil
}

func (b *cdpBackend) terminate() {
	b.terminating.Store(true)
	b.client.close()

	if b.proc == nil {
		return
	}
	if err := terminateProcess(b.proc.cmd); err != nil && !errors.Is(err, os.ErrProcessDone) {
		_ = b.proc.cmd.Process.Kill()
	}
	go func() {
		select {
		case <-b.proc.exited:
		case <-time.After(5 * time.Second):
			_ = b.proc.cmd.Process.Kill()
			<-b.proc.exited
		}
		b.cleanup()
	}()
}

func (b *cdpBackend) cleanup() {
	b.cleanupOnce.Do(func() {
		if b.client != nil {
			b.client.close()
		}
		if b.ownDataDir && !b.opts.KeepDataDir {
			_ = os.RemoveAll(b.dataDir)
		}
	})
}

func buildBrowserArgs(opts Options, dataDir string) []string {
	args := append([]string{}, opts.BrowserArgs...)
	args = append(args,
		"--user-data-dir="+dataDir,
		"--remote-debugging-port=0",
		"--remote-debugging-address=127.0.0.1",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-mode",
		"--window-size="+strconv.Itoa(opts.Width)+","+strconv.Itoa(opts.Height),
	)
	if opts.Debug {
		args = append(args, "--auto-open-devtools-for-tabs")
	}
	args = append(args, "--app="+opts.URL)
	return args
}

func prepareDataDir(dir string) (string, bool, error) {
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", false, err
		}
		return dir, false, nil
	}
	tmp, err := os.MkdirTemp("", "wvfallback-profile-*")
	if err != nil {
		return "", false, err
	}
	return tmp, true, nil
}

type browserProcess struct {
	cmd    *exec.Cmd
	logs   *tailBuffer
	waitCh chan error
	exited chan struct{}
	err    error // valid after exited is closed
}

func startBrowserProcess(path string, args []string) (*browserProcess, error) {
	cmd := exec.Command(path, args...)
	logs := newTailBuffer(16 << 10)
	cmd.Stdout = io.Discard
	cmd.Stderr = logs

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	p := &browserProcess{
		cmd:    cmd,
		logs:   logs,
		waitCh: make(chan error, 1),
		exited: make(chan struct{}),
	}
	go func() {
		p.err = cmd.Wait()
		p.waitCh <- p.err
		close(p.exited)
	}()
	return p, nil
}

func terminateAndWait(p *browserProcess, timeout time.Duration) {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	if err := terminateProcess(p.cmd); err != nil && !errors.Is(err, os.ErrProcessDone) {
		_ = p.cmd.Process.Kill()
	}
	select {
	case <-p.exited:
	case <-time.After(timeout):
		_ = p.cmd.Process.Kill()
		<-p.exited
	}
}

func waitForDevToolsPort(proc *browserProcess, portFile string, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	for {
		select {
		case <-proc.exited:
			return 0, browserStartError(proc.cmd.Path, proc.err, proc.logs.String())
		default:
		}

		if data, err := os.ReadFile(portFile); err == nil {
			if port, err := parseDevToolsActivePort(data); err == nil {
				return port, nil
			}
		}

		if time.Now().After(deadline) {
			return 0, browserTimeoutError(proc.cmd.Path, timeout.String(), proc.logs.String())
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// parseDevToolsActivePort parses Chrome's DevToolsActivePort file. The file has
// the debugging port on the first line and the browser websocket path on the
// second line.
func parseDevToolsActivePort(data []byte) (int, error) {
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 {
		return 0, errors.New("DevToolsActivePort is incomplete")
	}
	port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || port <= 0 || port > 65535 {
		return 0, fmt.Errorf("invalid DevTools port %q", strings.TrimSpace(lines[0]))
	}
	return port, nil
}

type cdpTarget struct {
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func waitForPageTarget(ctx context.Context, proc *browserProcess, port int, wantURL string) (string, error) {
	httpClient := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
	}
	listURL := fmt.Sprintf("http://127.0.0.1:%d/json/list", port)

	for {
		select {
		case <-proc.exited:
			return "", browserStartError(proc.cmd.Path, proc.err, proc.logs.String())
		default:
		}

		if wsURL := fetchPageTarget(ctx, httpClient, listURL, wantURL); wsURL != "" {
			return wsURL, nil
		}

		select {
		case <-ctx.Done():
			return "", browserTimeoutError(proc.cmd.Path, "startup timeout", proc.logs.String())
		case <-proc.exited:
			return "", browserStartError(proc.cmd.Path, proc.err, proc.logs.String())
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func fetchPageTarget(ctx context.Context, client *http.Client, listURL, wantURL string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var targets []cdpTarget
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&targets); err != nil {
		return ""
	}

	var fallback string
	for _, target := range targets {
		if target.Type != "page" || target.WebSocketDebuggerURL == "" {
			continue
		}
		if target.URL == wantURL {
			return target.WebSocketDebuggerURL
		}
		if fallback == "" {
			fallback = target.WebSocketDebuggerURL
		}
	}
	return fallback
}

// tailBuffer is a fixed-size, concurrency-safe writer used to capture browser
// stderr for error messages without growing without bound.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func newTailBuffer(max int) *tailBuffer {
	return &tailBuffer{max: max}
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-b.max:]...)
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}
