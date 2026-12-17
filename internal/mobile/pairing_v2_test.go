package mobile

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/mlkem/mlkemtest"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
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
	transcript := []byte(strings.Join([]string{"croptop-pairing-v2", info.Origin, info.ID, info.IPNS, strconv.FormatInt(info.ExpiresAt, 10), info.SenderPublicKey, public, info.ReceiverPublicKey, encode(ct)}, "\n"))
	salt := sha256.Sum256(transcript)
	derive := func(label string, n int) []byte {
		b, err := hkdf.Key(sha256.New, bytes.Join([][]byte{secret, pq}, nil), salt[:], "croptop-pairing-"+label+"-v2", n)
		must(err)
		return b
	}
	key := derive("key", 32)
	code := fmt.Sprintf("%08d", binary.BigEndian.Uint32(derive("code", 4))%100000000)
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
