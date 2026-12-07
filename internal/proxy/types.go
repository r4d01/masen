// Package proxy is the host-side filtering HTTP/1.1 proxy served on the
// control listener. The allowlist is checked before any name is resolved;
// resolved addresses are filtered and only the checked address is dialled.
package proxy

import (
	"context"
	"net/netip"
)

// Resolver resolves a host name. *net.Resolver satisfies it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Refusal is one distinct refused request.
type Refusal struct {
	Method string
	Host   string
	Port   int
	Reason string
	Count  int
}
