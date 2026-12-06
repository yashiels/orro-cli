package tuya

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"

	"github.com/yashiels/orro-cli/internal/config"
)

func TestAppWireVector(t *testing.T) {
	raw, err := os.ReadFile("testdata/appapi-wire.json")
	if err != nil {
		t.Fatal(err)
	}
	var vector struct {
		RequestID string            `json:"request_id"`
		Ecode     string            `json:"ecode"`
		NonceHex  string            `json:"nonce_hex"`
		Key       string            `json:"key"`
		ChKey     string            `json:"chkey"`
		Payload   json.RawMessage   `json:"payload"`
		Encrypted string            `json:"encrypted"`
		Params    map[string]string `json:"params"`
		Canonical string            `json:"canonical"`
		Sign      string            `json:"sign"`
		Response  string            `json:"response"`
		Decrypted json.RawMessage   `json:"decrypted"`
	}
	if err := json.Unmarshal(raw, &vector); err != nil {
		t.Fatal(err)
	}
	key := smartLife.deriveKey(vector.RequestID, vector.Ecode)
	if string(key) != vector.Key {
		t.Fatalf("derived key = %q", key)
	}
	if smartLife.channelKey() != vector.ChKey {
		t.Fatal("channel key mismatch")
	}
	nonce, err := hex.DecodeString(vector.NonceHex)
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, vector.Payload); err != nil {
		t.Fatal(err)
	}
	encrypted, err := appEncrypt(key, nonce, compact.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if encrypted != vector.Encrypted {
		t.Fatal("request ciphertext mismatch")
	}
	params := appParams(AppSession{SID: "fixture-sid", InstallID: "fixture-install"}, "thing.m.device.dp.publish", "1.0", vector.RequestID, "1796550000", encrypted)
	want := make(url.Values)
	for k, v := range vector.Params {
		want.Set(k, v)
	}
	want.Set("sign", vector.Sign)
	if !reflect.DeepEqual(params, want) {
		t.Fatalf("wire params differ: got %v, want %v", params, want)
	}
	if appCanonical(params) != vector.Canonical || smartLife.sign(appCanonical(params)) != vector.Sign {
		t.Fatal("canonical signature mismatch")
	}
	decrypted, err := appDecrypt(key, vector.Encrypted)
	if err != nil || !bytes.Equal(decrypted, compact.Bytes()) {
		t.Fatalf("decrypt request: %s, %v", decrypted, err)
	}
	decrypted, err = appDecrypt(key, vector.Response)
	if err != nil || !bytes.Equal(decrypted, vector.Decrypted) {
		t.Fatalf("decrypt gzip response: %s, %v", decrypted, err)
	}
}

func TestAppDPBoundaries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
			return
		}
		key := smartLife.deriveKey(r.Form.Get("requestId"), "fixture-ecode")
		raw, err := appDecrypt(key, r.Form.Get("postData"))
		if err != nil {
			t.Error(err)
			return
		}
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Error(err)
			return
		}
		if payload["devId"] != "fixture-device" {
			t.Errorf("devId: %v", payload)
		}
		var result string
		switch r.Form.Get("a") {
		case "thing.m.device.dp.publish":
			if r.Form.Get("v") != "1.0" || payload["gwId"] != "fixture-device" || payload["dps"] != `{"150":false}` {
				t.Errorf("publish wire: %v", payload)
			}
			result = "true"
		case "thing.m.device.dp.get":
			if r.Form.Get("v") != "2.0" {
				t.Error("status version")
			}
			result = `{"152":{"value":760,"time":123},"6":{"value":false,"time":124},"155":"mem1","159":{"value":"AvgDOQReAvg=","time":125}}`
		default:
			t.Errorf("unexpected action: %s", r.Form.Get("a"))
			return
		}
		encrypted, err := appEncrypt(key, make([]byte, 12), []byte(`{"success":true,"t":1,"result":`+result+`}`))
		if err != nil {
			t.Error(err)
			return
		}
		encoded, err := json.Marshal(map[string]any{"success": true, "result": encrypted})
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = w.Write(encoded)
	}))
	defer server.Close()
	client := newAppClient(&config.Config{}, AppSession{SID: "fixture-sid", Ecode: "fixture-ecode", InstallID: "fixture-install", MobileURL: server.URL})
	if err := client.DPPublish(context.Background(), "fixture-device", map[string]any{"150": false}); err != nil {
		t.Fatal(err)
	}
	status, err := client.DPGet(context.Background(), "fixture-device")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"152": float64(760), "6": false, "155": "mem1", "159": "AvgDOQReAvg="}
	if !reflect.DeepEqual(status, want) {
		t.Fatalf("status = %v", status)
	}
}
