//go:build linux || darwin

package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// contentService is a fileService whose downloads are content, and which answers an upload with the checksum of what
// arrived. A request with "hold" waits in the middle of its file until open is closed.
func contentService(t *testing.T, content []byte) *fileService {
	t.Helper()
	s := &fileService{heldService: &heldService{reached: make(chan struct{}, 64), open: make(chan struct{})}}
	pause := func(r *http.Request) {
		if r.URL.Query().Get("hold") == "" {
			return
		}
		s.reached <- struct{}{}
		select {
		case <-s.open:
		case <-r.Context().Done():
		}
	}
	half := len(content) / 2
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			sum := sha256.New()
			_, _ = io.CopyN(sum, r.Body, int64(half))
			pause(r)
			_, _ = io.Copy(sum, r.Body)
			_, _ = io.WriteString(w, hex.EncodeToString(sum.Sum(nil)))
			return
		}
		w.Header().Set("X-Announced-Size", strconv.Itoa(len(content)))
		_, _ = w.Write(content[:half])
		_ = http.NewResponseController(w).Flush()
		pause(r)
		_, _ = w.Write(content[half:])
	}))
	t.Cleanup(s.Close)
	return s
}

// A download and an upload that are in the middle of their files when an update hands the vault over go on in the old
// process and end with whole files, and the program after the update moves others meanwhile.
func TestUpdateKeepsRunningFileTransfers(t *testing.T) {
	// More than the buffers of all connections on the way hold, so half of an upload is still to be read at the update.
	content := make([]byte, 48<<20)
	_, _ = rand.NewChaCha8([32]byte{}).Read(content)
	digest := sha256.Sum256(content)
	sum := hex.EncodeToString(digest[:])
	service, dir := contentService(t, content), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sent"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	r := newCallUpdateRigOf(t, service.releasing(dir), nil)
	move := func(operation, name, query string) <-chan ranCommand {
		return r.run(t, "invoke", operation, "--connection", "held", "--arg", "local_path="+filepath.Join(dir, name),
			"--arg", "query="+query)
	}
	wantMoved := func(name string, ran ranCommand, want string) {
		t.Helper()
		if ran.code != exitOK || !strings.Contains(ran.stdout, want) || ran.stderr != "" {
			t.Errorf("%s: %+v, want %s", name, ran, want)
		}
	}
	uploaded := `"received":"` + sum + `","sha256":"` + sum + `"`
	downloaded := `{"sha256":"` + sum + `","size":` + strconv.Itoa(len(content)) + `}`

	download, upload := move(fileDownload, "running", "hold=1"), move(fileUpload, "sent", "hold=1")
	service.awaitRequest(t)
	service.awaitRequest(t)
	successor := r.update(t)
	wantMoved("a download after the update", awaitCommand(t, move(fileDownload, "after", "")), downloaded)
	wantMoved("an upload after the update", awaitCommand(t, move(fileUpload, "sent", "")), uploaded)
	if parts, _ := filepath.Glob(filepath.Join(dir, "*.part")); !r.oldRuns() || len(parts) != 1 {
		t.Errorf("the old process runs = %t with the temporary files %v, want its download under way", r.oldRuns(), parts)
	}
	close(service.open)
	wantMoved("the download", awaitCommand(t, download), downloaded)
	wantMoved("the upload", awaitCommand(t, upload), uploaded)
	r.awaitOldEnd(t)
	if !processAlive(successor) {
		t.Error("the successor ended with the old process")
	}
	wantOnly(t, dir, "after", "running", "sent")
	for _, name := range []string{"after", "running"} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(got, content) {
			t.Errorf("the file %s holds %d bytes, %v, want the %d of the service", name, len(got), err, len(content))
		}
	}
	wantCounts(t, r.results(t, 5), map[string]int{"vault.handover success": 1, fileDownload + " success": 2,
		fileUpload + " success": 2})
}
