//go:build integration

package ide

import (
	"context"
	"net"
)

// SetDial replaces the dial function, before the link serves.
func (k *Link) SetDial(f func(ctx context.Context, addr string) (net.Conn, error)) { k.dial = f }
