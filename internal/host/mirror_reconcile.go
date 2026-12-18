package host

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/go-cid"
	sitegateway "github.com/mejango/croptop/internal/gateway"
	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/siteidentity"
)

const maxMirrorInventory = 4 << 20

// signedMirrorHead reads the content and sequence from a key-validated record.
func signedMirrorHead(b []byte) (string, uint64, error) {
	record, err := ipns.UnmarshalRecord(b)
	if err != nil {
		return "", 0, err
	}
	value, err := record.Value()
	if err != nil {
		return "", 0, err
	}
	root := strings.TrimPrefix(value.String(), "/ipfs/")
	id, err := cid.Decode(root)
	if err != nil || value.String() != "/ipfs/"+id.String() {
		return "", 0, fmt.Errorf("expected an IPFS root")
	}
	seq, err := record.Sequence()
	return root, seq, err
}

// A renewal on the public routing endpoint is only a hint. Check known replicas,
// and only consult a configured Worker about the root the site actually signed.
func (h *Host) reconcileRenewal(origin, name string, b []byte) {
	if origin == "" || !h.trustsForwarder(origin) {
		return
	}
	origin = strings.ToLower(origin)
	for _, label := range strings.Split(origin, ".") {
		if !sitegateway.ValidClaimLabel(label) {
			return
		}
	}
	root, seq, err := signedMirrorHead(b)
	if err != nil || !h.mirrorNeeded(name, root, seq) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	e := h.reg.Keys[name]
	if e == nil || e.CID == "" || time.Now().Before(h.mirrorCheckAfter[name]) {
		return
	}
	// A missed record-only push changes the sequence without moving the
	// root. Still require the Worker's signed push proof in confirmMirror.
	if e.CID == root && (len(e.Binding) == 0 || !ipfs.HasIPNSProof(b)) {
		return
	}
	select {
	case h.mirrorChecks <- struct{}{}:
	default:
		return
	}
	if h.mirrorCheckAfter == nil {
		h.mirrorCheckAfter = make(map[string]time.Time)
	}
	h.mirrorCheckAfter[name] = time.Now().Add(time.Minute)
	go func() {
		defer func() { <-h.mirrorChecks }()
		job := &mirrorJob{IPNS: name, CID: root, Sequence: seq, Record: b, SigningHost: origin, Base: "https://" + root + "." + origin + "/"}
		if err := h.confirmMirror(job); err != nil {
			h.log("mirror check %s: %v", name, err)
		}
	}()
}

func (h *Host) confirmMirror(job *mirrorJob) error {
	client := &http.Client{
		Transport: h.mirrorTransport, Timeout: 12 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	endpoint := "https://" + job.SigningHost + "/v0/host/keys/" + job.IPNS + "?mirror=" + job.CID + "&sequence=" + strconv.FormatUint(job.Sequence, 10)
	resp, err := client.Get(endpoint)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("host returned %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxMirrorInventory+1))
	if err != nil {
		return err
	}
	if len(b) > maxMirrorInventory {
		return fmt.Errorf("hosted inventory exceeds %d bytes", maxMirrorInventory)
	}
	var head struct {
		IPNS, CID                string
		Sequence                 *uint64
		Files                    []string
		Binding, Succession, Sig []byte
		SigMLDSA                 []byte `json:"sig_mldsa"`
		Time                     int64
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return err
	}
	if head.IPNS != job.IPNS || head.CID != job.CID || head.Sequence == nil || *head.Sequence != job.Sequence || head.Files == nil {
		return fmt.Errorf("hosted inventory does not confirm the signed head")
	}
	// A renewal can arrive long after the original upload. Its validated
	// IPNS record fixes the exact CID and sequence covered by the saved proof.
	if len(head.Binding)+len(head.SigMLDSA)+len(head.Succession) > 0 {
		msg := PushMessage(job.SigningHost, job.IPNS, job.CID, job.Sequence, head.Time)
		if len(head.Binding) == 0 || !authorized(job.IPNS, siteidentity.PushDomain, msg, head.Sig, head.Binding, head.SigMLDSA) {
			return fmt.Errorf("invalid mirror authorization")
		}
	}
	job.Binding, job.Succession = head.Binding, head.Succession
	job.Files = head.Files
	_, err = h.enqueueMirror(job)
	return err
}
