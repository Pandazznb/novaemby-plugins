package main

import (
	"context"
	"sync"
)

type requestTrace struct {
	mu           sync.RWMutex
	provider     string
	providerName string
}

type requestTraceKey struct{}

func withRequestTrace(ctx context.Context) (context.Context, *requestTrace) {
	if ctx == nil {
		ctx = context.Background()
	}
	trace := &requestTrace{}
	return context.WithValue(ctx, requestTraceKey{}, trace), trace
}

func setRequestTraceProvider(ctx context.Context, provider doubanProvider, name string) {
	if ctx == nil {
		return
	}
	trace, _ := ctx.Value(requestTraceKey{}).(*requestTrace)
	if trace == nil {
		return
	}
	providerID := string(provider)
	if providerID != "" && name == "" {
		name = providerLabel(provider)
	}
	if providerID == "" && name == "" {
		return
	}
	trace.mu.Lock()
	if providerID != "" {
		trace.provider = providerID
	}
	if name != "" {
		trace.providerName = name
	}
	trace.mu.Unlock()
}

func syncRequestTraceProvider(ctx context.Context, provider, providerName string) {
	setRequestTraceProvider(ctx, doubanProvider(provider), providerName)
}

func (t *requestTrace) providerInfo() (string, string) {
	if t == nil {
		return "", ""
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.provider, t.providerName
}
