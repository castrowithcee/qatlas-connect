package provider

import (
	"context"
	"io"
	"net"

	"github.com/castrowithcee/qatlas-connect/internal/membudget"
)

// What a call holds in memory counts against the budget of its process, where it has one. The answers of every
// client of this package count by themselves; the functions here are for the rest.

// ReadUpload reads the whole of a local file that a call sends.
func ReadUpload(ctx context.Context, upload io.Reader) ([]byte, error) {
	return io.ReadAll(membudget.Reader(ctx, upload))
}

// BudgetConn returns conn, on which a call speaks another protocol than HTTP, so what its service sends counts.
func BudgetConn(ctx context.Context, conn net.Conn) net.Conn { return membudget.Conn(ctx, conn) }

// BeforeWait must run before a call waits for another one of the same process, which may read a large answer.
func BeforeWait(ctx context.Context) { membudget.Pause(ctx) }
