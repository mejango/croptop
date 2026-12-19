package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExtensionSettingsLimits(t *testing.T) {
	valid := func() Extension {
		return Extension{
			ID: "notes", Name: "Notes", Version: "1", Slot: "post-footer", Height: 120, HTML: "<p>Notes</p>",
			Origins: []string{"https://comments.example.org"}, Fields: []ExtensionField{{Key: "title", Label: "Title", Value: "Notes"}},
		}
	}
	check := func(t *testing.T, want bool, items ...Extension) {
		t.Helper()
		raw, err := json.Marshal(items)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ExtensionSettings(raw)
		if (err == nil) != want {
			t.Fatalf("wanted valid=%t, got %v", want, err)
		}
	}
	check(t, true, valid())
	withProvider := valid()
	withProvider.SignInOrigin = withProvider.Origins[0]
	check(t, true, withProvider)
	bridge := withProvider
	bridge.BridgeReviewType = "review.v1:ask_me"
	check(t, true, bridge)
	bridge.BridgeResultType = bridgeMessageType("a:" + strings.Repeat("x", 126))
	encoded, err := json.Marshal([]Extension{bridge})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ExtensionSettings(encoded); err != nil || string(got) != string(encoded) {
		t.Fatalf("bridge round-trip: %s, %v", got, err)
	}
	base, err := json.Marshal([]Extension{withProvider})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"bridgeReviewType", "bridgeResultType"} {
		for _, bad := range []string{`""`, "null", "123", `"a"`, `"a:b:c"`, `"A:b"`, `"a:_b"`, `"a:b\n"`, `"a:` + strings.Repeat("x", 127) + `"`} {
			input := strings.Replace(string(base), "[{", `[{"`+key+`":`+bad+`,`, 1)
			if _, err := ExtensionSettings([]byte(input)); err == nil {
				t.Fatalf("accepted %s=%s", key, bad)
			}
		}
	}
	for _, route := range []string{"/", "/auth/start", "/v1/login.html/", "/.well-known/sign_in", "/" + strings.Repeat("x", 255)} {
		item := withProvider
		item.SignInPath = &route
		check(t, true, item)
		item.SignInOrigin = ""
		check(t, false, item)
	}
	for _, route := range []string{"", "login", "//other.test", "/go//login", "/../login", "/a/./b", "/a%2fb", "/auth?", "/auth#hash", "/auth\\x", "/auth\n", "/" + strings.Repeat("x", 256)} {
		item := withProvider
		item.SignInPath = &route
		check(t, false, item)
	}
	withProvider.IdentityEnabled = true
	check(t, false, withProvider)
	withProvider.SignInEnabled = true
	check(t, true, withProvider)
	withProvider.ShareIdentity = true
	check(t, true, withProvider)
	withProvider.IdentityEnabled = false
	check(t, false, withProvider)
	withProvider.ShareIdentity = false
	check(t, true, withProvider)
	for name, change := range map[string]func(*Extension){
		"missing provider":    func(x *Extension) { x.SignInEnabled = true },
		"undeclared provider": func(x *Extension) { x.SignInOrigin = "https://other.example.org" },
		"storage":             func(x *Extension) { x.Storage = "global" },
		"height":              func(x *Extension) { x.Height = 1201 },
		"slot":                func(x *Extension) { x.Slot = "body" },
		"size":                func(x *Extension) { x.HTML = strings.Repeat("a", 80*1024+1) },
		"field":               func(x *Extension) { x.Fields = append(x.Fields, x.Fields[0]) },
		"value":               func(x *Extension) { x.Fields[0].Value = strings.Repeat("a", 4097) },
		"origins":             func(x *Extension) { x.Origins = nil },
		"unencrypted":         func(x *Extension) { x.Origins[0] = "http://comments.example.org" },
		"wildcard":            func(x *Extension) { x.Origins[0] = "https://*.example.org" },
	} {
		t.Run(name, func(t *testing.T) {
			x := valid()
			change(&x)
			check(t, false, x)
		})
	}
	var many []Extension
	for _, id := range "abcdefghijklmnopq" {
		x := valid()
		x.ID = string(id)
		many = append(many, x)
	}
	check(t, true, many[:16]...)
	check(t, false, many...)
	for i := range many {
		many[i].HTML = strings.Repeat("a", 64*1024)
	}
	check(t, false, many[:8]...)
}
