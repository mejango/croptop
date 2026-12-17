package mobile

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/mlkem/mlkemtest"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Test-only v2 proposal. The desktop offers both keys, the phone encapsulates.
// These intentionally public seeds and nonce must never be used for real keys.
func TestPairingV2Proposal(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sender, err := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{1}, 32))
	must(err)
	receiver, err := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{2}, 32))
	must(err)
	kem, err := mlkem.NewDecapsulationKey768(bytes.Repeat([]byte{3}, 64))
	must(err)
	coins := bytes.Repeat([]byte{4}, 32)
	pq, ct, err := mlkemtest.Encapsulate768(kem.EncapsulationKey(), coins)
	must(err)
	secret, err := receiver.ECDH(sender.PublicKey())
	must(err)
	encode := base64.StdEncoding.EncodeToString
	var v1 struct{ Info PairingInfo }
	data, err := os.ReadFile("../../testdata/mobile-pairing-v1.json")
	must(err)
	must(json.Unmarshal(data, &v1))
	info := v1.Info
	info.SenderPublicKey = encode(sender.PublicKey().Bytes())
	info.ReceiverPublicKey = encode(receiver.PublicKey().Bytes())
	public := encode(kem.EncapsulationKey().Bytes())
	desktop := &PairingSender{sender, kem}
	claimed := info
	claimed.Version, claimed.KEMPublicKey, claimed.KEMCiphertext = 2, public, encode(ct)
	key, code, err := desktop.Secrets(claimed)
	must(err)
	for name, mutate := range map[string]func(*PairingInfo){
		"version":                 func(i *PairingInfo) { i.Version = 0 },
		"sender":                  func(i *PairingInfo) { i.SenderPublicKey = i.ReceiverPublicKey },
		"encapsulation key":       func(i *PairingInfo) { i.KEMPublicKey = "" },
		"noncanonical ciphertext": func(i *PairingInfo) { i.KEMCiphertext += "\n" },
		"low order point":         func(i *PairingInfo) { i.ReceiverPublicKey = encode(make([]byte, 32)) },
		"delimiter":               func(i *PairingInfo) { i.ID += "\n" },
	} {
		bad := claimed
		mutate(&bad)
		if _, _, err := desktop.Secrets(bad); err == nil {
			t.Errorf("accepted changed %s", name)
		}
	}
	transcript := PairingTranscript(claimed)
	block, err := aes.NewCipher(key)
	must(err)
	gcm, err := cipher.NewGCM(block)
	must(err)
	nonce := bytes.Repeat([]byte{5}, gcm.NonceSize())
	const plaintext = "Croptop pairing v2 conformance test"
	sealed := gcm.Seal(nil, nonce, []byte(plaintext), transcript)
	fixture := map[string]any{
		"v": 2, "info": info, "senderPrivateKey": sender.Bytes(), "receiverPrivateKey": receiver.Bytes(),
		"kemSeed": kem.Bytes(), "kemPublicKey": public, "kemRandomness": coins, "kemCiphertext": ct,
		"kemSecret": pq, "x25519Secret": secret, "aesKey": key, "confirmationCode": code,
		"nonce": nonce, "plaintext": plaintext, "ciphertext": sealed,
	}
	got, err := json.MarshalIndent(fixture, "", "  ")
	must(err)
	const path = "../../testdata/mobile-pairing-v2.json"
	want, err := os.ReadFile(path)
	must(err)
	if !bytes.Equal(bytes.TrimSpace(want), got) {
		t.Fatal("v2 pairing fixture changed")
	}
}

func TestHybridPairingRelayVersionAndExpiry(t *testing.T) {
	sender, err := NewPairingSender(true)
	if err != nil {
		t.Fatal(err)
	}
	offer := pairingInput{PairingOffer: sender.Offer()}
	start := []string{"pairings"}
	relay := NewHybridPairingRelay("https://app.crop.top")
	now := time.Unix(2000000000, 0)
	relay.now = func() time.Time { return now }
	if status, _ := NewPairingRelay(relay.origin).apply("POST", start, "site", "", offer); status != 400 {
		t.Fatal("v1 accepted v2 offer")
	}
	for _, field := range []string{"version", "kem", "sender"} {
		invalid := offer
		switch field {
		case "version":
			invalid.Version = 0
		case "kem":
			invalid.KEMPublicKey = ""
		case "sender":
			invalid.SenderPublicKey = "invalid"
		}
		if status, _ := relay.apply("POST", start, "site", "", invalid); status != 400 {
			t.Errorf("accepted invalid %s", field)
		}
	}
	status, created := relay.apply("POST", start, "site", "", offer)
	if status != 201 {
		t.Fatal(status)
	}
	var link struct{ ID, Capability string }
	body, err := json.Marshal(created)
	if err != nil || json.Unmarshal(body, &link) != nil || link.ID == "" || link.Capability == "" {
		t.Fatal("invalid link")
	}
	path := []string{"pairings", link.ID}
	if status, _ := relay.apply("GET", path, "", "", pairingInput{}); status != 403 {
		t.Fatal("unauthorized read")
	}
	now = now.Add(10 * time.Minute)
	if status, _ := relay.apply("GET", path, "", link.Capability, pairingInput{}); status != 404 || len(relay.entries) != 0 {
		t.Fatal("retained expired offer")
	}
}
