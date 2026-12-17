package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func hybridReceiverCommand(t *testing.T, ctx context.Context) *exec.Cmd {
	t.Helper()
	for _, env := range []string{"CROPTOP_TEST_SWIFT_RECEIVER", "CROPTOP_TEST_ANDROID_RECEIVER"} {
		if executable := os.Getenv(env); executable != "" {
			t.Log("Testing", env)
			return exec.CommandContext(ctx, executable)
		}
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node WebCrypto unavailable")
	}
	if os.Getenv("CROPTOP_TEST_BROWSER") == "" && os.Getenv("CROPTOP_TEST_MLKEM_WASM") == "" && exec.Command(node, "-e", "process.exit(typeof globalThis.crypto?.subtle?.encapsulateBits === 'function' ? 0 : 1)").Run() != nil {
		t.Skip("Node needs ML-KEM WebCrypto support")
	}
	if engine := os.Getenv("CROPTOP_TEST_BROWSER"); engine != "" {
		t.Log("Testing browser", engine)
		return exec.CommandContext(ctx, node, "../../scripts/pairing-check/receiver.mjs", engine)
	}
	return exec.CommandContext(ctx, node, "../../testdata/pairing-v2-receiver.mjs")
}

func TestHybridPairingExchange(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := hybridReceiverCommand(t, ctx)
	s, site, h := phoneTestServer(t)
	s.hybridPairing = true
	markPhoneHosted(t, s, site)
	phoneHostedFixture(t, s, site, func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/complete") {
			data, err := io.ReadAll(r.Body)
			if err != nil || bytes.Contains(data, []byte("PRIVATE KEY")) || bytes.Contains(data, []byte("pem")) {
				t.Error("invalid encrypted relay body")
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
		}
		return false
	})
	phoneRequest(t, h, "POST", preparationPath(site), preparationBody(preparationTestID, false, false), nil)
	status := awaitPreparation(t, h, site, preparationTestID, "ready", "failed")
	if status.Connection == nil {
		t.Fatal("no pairing offer")
	}
	path := "/v0/croptop/sites/" + site.ID + "/phone/" + status.Connection.ID
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if cmd.ProcessState == nil {
			cmd.Wait()
		}
		if t.Failed() {
			t.Log(stderr.String())
		}
	}()
	fmt.Fprintln(in, status.Connection.URL)
	scanner := bufio.NewScanner(out)
	if !scanner.Scan() {
		t.Fatal("receiver did not derive a code")
	}
	code := scanner.Text()
	w := phoneRequest(t, h, "GET", path, "", nil)
	var desktop struct{ Code string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &desktop) != nil || len(code) != 8 || code != desktop.Code {
		t.Fatal("confirmation codes differ")
	}
	if phoneRequest(t, h, "POST", path+"/confirm", `{"code":"wrong"}`, nil).Code != 409 {
		t.Fatal("wrong code accepted")
	}
	if phoneRequest(t, h, "POST", path+"/confirm", `{"code":"`+code+`"}`, nil).Code != 200 {
		t.Fatal("confirmation failed")
	}
	fmt.Fprintln(in, "confirmed")
	in.Close()
	pem, err := s.Node.Keystore().ExportPEM(site.ID)
	expected := fmt.Sprintf("%x", sha256.Sum256(pem))
	if os.Getenv("CROPTOP_TEST_SWIFT_RECEIVER") != "" {
		// Swift exposes only the identity derived from the imported key.
		expected = site.IPNS
	}
	if err != nil || !scanner.Scan() || scanner.Text() != expected {
		t.Fatal("receiver did not restore fixture identity")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if w := phoneRequest(t, h, "GET", path, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "consumed") {
		t.Fatal("consumption not acknowledged")
	}
}
