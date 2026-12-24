package provider

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/membudget"
	"golang.org/x/net/http/httpproxy"
)

// budgetedCall is the context of a call that holds held bytes of b.
func budgetedCall(t *testing.T, b *membudget.Budget, held int64) (*membudget.Share, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	share, err := b.Admit(ctx, held)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(share.Release)
	return share, WithProxy(membudget.With(ctx, share), httpproxy.Config{})
}

// read reads the answer of size bytes the service sends.
func read(ctx context.Context, service *httptest.Server, size int) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, service.URL+"?size="+strconv.Itoa(size), nil)
	if err != nil {
		return err
	}
	resp, err := NoRedirectClient(20*time.Second, nil, Trust{}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err == nil && len(data) != size {
		err = errors.New("the answer is not whole")
	}
	return err
}

func sizedService(t *testing.T) *httptest.Server {
	t.Helper()
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		size, _ := strconv.Atoi(r.FormValue("size"))
		_, _ = w.Write(make([]byte, size))
	}))
	t.Cleanup(service.Close)
	return service
}

// The largest answer arrives while another call waits for memory, which gets it once the first call ended. Small
// answers, such as tokens calls wait for together, never wait.
func TestTheLargestAnswerArrivesWhileOthersWait(t *testing.T) {
	service := sizedService(t)
	const largest = 8 << 20
	b := membudget.New(1<<20, largest)
	_, arguments := budgetedCall(t, b, 900<<10)
	large, largeCtx := budgetedCall(t, b, 1)
	_, waitingCtx := budgetedCall(t, b, 1)

	if err := read(largeCtx, service, largest); err != nil {
		t.Fatalf("the largest answer: %v", err)
	}
	waiting := make(chan error, 1)
	go func() { waiting <- read(waitingCtx, service, 2<<20) }()
	select {
	case err := <-waiting:
		t.Fatalf("an answer without memory ended with %v, want it to wait", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := read(arguments, service, tokenAnswerLimit); err != nil {
		t.Errorf("an answer as large as that of a token endpoint: %v", err)
	}
	large.Release()
	if err := <-waiting; err != nil {
		t.Errorf("the answer that waited: %v", err)
	}
}

// Uploads a call reads as a whole count, and one that waits for memory ends with the time of its call.
func TestAnUploadReadAsAWholeCounts(t *testing.T) {
	b := membudget.New(1<<20, 8<<20)
	_, holderCtx := budgetedCall(t, b, 1)
	share, ctx := budgetedCall(t, b, 1)
	if data, err := ReadUpload(holderCtx, bytes.NewReader(make([]byte, 2<<20))); err != nil || len(data) != 2<<20 {
		t.Fatalf("ReadUpload() = %d bytes, %v", len(data), err)
	}
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, err := ReadUpload(short, bytes.NewReader(make([]byte, 1<<20))); !errors.Is(err, context.DeadlineExceeded) || !share.Expired() {
		t.Errorf("ReadUpload() without memory = %v, want the end of its time", err)
	}
}
