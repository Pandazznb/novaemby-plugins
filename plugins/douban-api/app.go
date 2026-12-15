package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

type application struct {
	mu       sync.RWMutex
	settings settings
	client   *http.Client

	cache    *cacheStore
	state    *stateStore
	upstream *upstreamClient

	apiMu        sync.RWMutex
	apiRuntime   *apiRuntime
	apiListenErr string
}

type apiRuntime struct {
	server   *http.Server
	listener net.Listener
	port     int
}

func (a *application) initialize(h *sdk.Host) error {
	cfg, err := settingsFromConfig(h.Config())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(h.DataDir(), 0o755); err != nil {
		return fmt.Errorf("创建插件数据目录失败: %w", err)
	}

	statePath := filepath.Join(h.DataDir(), "state.json")
	state, err := openStateWithLogs(statePath, filepath.Join(h.DataDir(), "request-logs.jsonl"))
	if err != nil {
		h.Warn("状态文件损坏，已保留备份并重新创建", "error", err.Error())
		_ = backupBrokenFile(statePath)
		state, err = openStateWithLogs(statePath, filepath.Join(h.DataDir(), "request-logs.jsonl"))
	}
	if err != nil {
		return fmt.Errorf("读取状态文件失败: %w", err)
	}

	cache, err := openCache(filepath.Join(h.DataDir(), "cache.json"))
	if err != nil {
		h.Warn("缓存文件损坏，已保留备份并重新创建", "error", err.Error())
		_ = backupBrokenFile(filepath.Join(h.DataDir(), "cache.json"))
		cache, err = openCache(filepath.Join(h.DataDir(), "cache.json"))
	}
	if err != nil {
		return fmt.Errorf("读取缓存文件失败: %w", err)
	}
	runtime.GC()
	debug.FreeOSMemory()

	client, err := makeHTTPClient(h.Proxy(), cfg.useNovaProxy, cfg.requestTimeout)
	if err != nil {
		return err
	}

	a.mu.Lock()
	a.settings = cfg
	a.client = client
	a.cache = cache
	a.state = state
	a.upstream = &upstreamClient{app: a, providers: &doubanProxyState{}}
	a.mu.Unlock()

	if cfg.apiPort > 0 {
		if err := a.replaceAPIServer(h, cfg.apiPort); err != nil {
			return fmt.Errorf("启动独立 API 服务失败（端口 %d）: %w", cfg.apiPort, err)
		}
	}

	h.Info("豆瓣API 插件已启动",
		"upstream", cfg.upstreamBase,
		"doubanProxyMode", cfg.doubanProxyMode,
		"useNovaProxy", cfg.useNovaProxy,
		"cacheEntries", cache.size(),
		"metadataEnabled", cfg.metadataEnabled,
		"apiPort", cfg.apiPort,
	)
	return nil
}

func (a *application) configure(h *sdk.Host, cfg sdk.Config) error {
	next, err := settingsFromConfig(cfg)
	if err != nil {
		return err
	}
	client, err := makeHTTPClient(h.Proxy(), next.useNovaProxy, next.requestTimeout)
	if err != nil {
		return err
	}
	a.mu.RLock()
	currentAPIPort := a.settings.apiPort
	a.mu.RUnlock()
	if next.apiPort != currentAPIPort {
		if next.apiPort == 0 {
			a.stopAPIServer()
			h.Info("独立 API 服务已关闭，使用 Nova 主入口")
		} else if err := a.replaceAPIServer(h, next.apiPort); err != nil {
			return fmt.Errorf("切换独立 API 端口失败（端口 %d）: %w", next.apiPort, err)
		}
	}
	a.mu.Lock()
	a.settings = next
	a.client = client
	a.mu.Unlock()
	h.Info("豆瓣API 配置已更新",
		"upstream", next.upstreamBase,
		"doubanProxyMode", next.doubanProxyMode,
		"useNovaProxy", next.useNovaProxy,
		"metadataEnabled", next.metadataEnabled,
		"apiPort", next.apiPort,
	)
	return nil
}

func (a *application) runtime() (settings, *http.Client, *cacheStore, *stateStore, *upstreamClient) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.settings, a.client, a.cache, a.state, a.upstream
}

func (a *application) shutdown(h *sdk.Host) {
	a.stopAPIServer()
	_, _, cache, state, _ := a.runtime()
	if cache != nil {
		if err := cache.flush(); err != nil {
			h.Error("缓存保存失败", "error", err.Error())
		}
	}
	if state != nil {
		if err := state.close(); err != nil {
			h.Error("状态保存失败", "error", err.Error())
		}
	}
}

func (a *application) replaceAPIServer(h *sdk.Host, port int) error {
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return err
	}
	next := &apiRuntime{
		port:     port,
		listener: listener,
		server: &http.Server{
			Handler:           a.publicHandler(),
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       60 * time.Second,
		},
	}

	a.apiMu.Lock()
	previous := a.apiRuntime
	a.apiRuntime = next
	a.apiListenErr = ""
	a.apiMu.Unlock()

	go a.serveAPIServer(h, next)
	if previous != nil {
		_ = previous.server.Close()
	}
	h.Info("独立 API 服务已监听", "port", port)
	return nil
}

func (a *application) serveAPIServer(h *sdk.Host, rt *apiRuntime) {
	err := rt.server.Serve(rt.listener)
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return
	}
	a.apiMu.Lock()
	if a.apiRuntime == rt {
		a.apiRuntime = nil
		a.apiListenErr = err.Error()
	}
	a.apiMu.Unlock()
	h.Error("独立 API 服务异常退出", "port", rt.port, "error", err.Error())
}

func (a *application) stopAPIServer() {
	a.apiMu.Lock()
	rt := a.apiRuntime
	a.apiRuntime = nil
	a.apiMu.Unlock()
	if rt != nil {
		_ = rt.server.Close()
	}
}

func (a *application) apiState() (int, bool, string) {
	a.apiMu.RLock()
	defer a.apiMu.RUnlock()
	if a.apiRuntime == nil {
		return 0, false, a.apiListenErr
	}
	return a.apiRuntime.port, true, ""
}

func (a *application) wrap(fn func(*sdk.Request) *sdk.Response) sdk.HandlerFunc {
	return func(_ *sdk.Host, r *sdk.Request) *sdk.Response {
		started := time.Now()
		ctx, trace := withRequestTrace(r.Context)
		r.Context = ctx
		resp := fn(r)
		if resp == nil {
			resp = sdk.Status(http.StatusNoContent)
		}
		cacheState := resp.Header.Get("X-Douban-Cache")
		errText := ""
		if resp.Status >= http.StatusBadRequest {
			var payload struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(resp.Body, &payload) == nil {
				errText = payload.Error
			}
			if errText == "" {
				errText = http.StatusText(resp.Status)
			}
		}
		loggedPath := normalizedRoute(r.Path)
		skipRequestLog := loggedPath == "/api/douban-api/page" || loggedPath == "/api/douban-api/status" ||
			loggedPath == "/api/douban-api/logs"
		if _, _, _, state, _ := a.runtime(); state != nil && !skipRequestLog {
			provider, providerName := trace.providerInfo()
			info := describeRequest(r)
			info.Provider = provider
			info.ProviderName = providerName
			state.recordRequest(
				r.Method,
				r.Path,
				resp.Status,
				time.Since(started),
				cacheState,
				errText,
				info,
				shouldShowInRecent(r.Method, r.Path),
			)
		}
		if strings.EqualFold(r.Method, http.MethodHead) {
			copyResp := *resp
			copyResp.Body = nil
			return &copyResp
		}
		return resp
	}
}

func makeHTTPClient(proxyValue string, useNovaProxy bool, timeout time.Duration) (*http.Client, error) {
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		transport = &http.Transport{}
	} else {
		transport = transport.Clone()
	}
	if !useNovaProxy {
		transport.Proxy = nil
	} else if strings.TrimSpace(proxyValue) != "" {
		proxyURL, err := url.Parse(proxyValue)
		if err != nil {
			return nil, fmt.Errorf("Nova 代理地址无效: %w", err)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	} else {
		transport.Proxy = http.ProxyFromEnvironment
	}
	transport.DialContext = newCmliussssFallbackDialer(transport.DialContext).DialContext
	return &http.Client{
		Transport: transport,
		Timeout:   timeout + 5*time.Second,
	}, nil
}

func backupBrokenFile(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	suffix := time.Now().UTC().Format("20060102T150405Z")
	return os.Rename(path, path+".corrupt-"+suffix)
}

func contextWithSettingsTimeout(ctx context.Context, cfg settings) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, cfg.requestTimeout)
}
