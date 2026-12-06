package tuya

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yashiels/orro-cli/internal/config"
)

var ErrSession = errors.New("session expired: run `orro login`")

const appBootstrapURL = "https://a1.tuyaeu.com/api.json"

type appProfile struct {
	appID, appSecret, certSHA256, appKey, packageName       string
	appVersion, sdkVersion, deviceCoreVersion, appRnVersion string
	ttid, channel, osSystem, platform, businessDomain, et   string
}

var smartLife = appProfile{
	appID: "ekmnwp9f5pnh3trdtpgy", appSecret: "r3me7ghmxjevrvnpemwmhw3fxtacphyg",
	certSHA256: "0FC361999CC0C35BA8ACA57DAA5593A20CF55727702EA85AD7B3228949F888FE",
	appKey:     "jfg5rs5kkmrj5mxahugvucrsvw43t48x", packageName: "com.tuya.smartlife",
	appVersion: "7.10.0", sdkVersion: "7.9.0", deviceCoreVersion: "7.9.0", appRnVersion: "7.8",
	ttid: "sdk_international@ekmnwp9f5pnh3trdtpgy", channel: "sdk", osSystem: "14", platform: "SM-M115F", et: "3",
}

func (p appProfile) certMessage() string {
	parts := make([]string, 0, len(p.certSHA256)/2)
	for i := 0; i < len(p.certSHA256); i += 2 {
		parts = append(parts, p.certSHA256[i:i+2])
	}
	return p.packageName + "_" + strings.Join(parts, ":")
}

func (p appProfile) material() string { return p.certMessage() + "_" + p.appKey + "_" + p.appSecret }

func appHMAC(key []byte, message string) string {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(message))
	return hex.EncodeToString(h.Sum(nil))
}

func (p appProfile) sign(canonical string) string {
	key := sha256.Sum256([]byte(p.material()))
	return appHMAC(key[:], canonical)
}

func (p appProfile) deriveKey(requestID, ecode string) []byte {
	message := p.material()
	if ecode != "" {
		message += "_" + ecode
	}
	return []byte(appHMAC([]byte(requestID), message)[:16])
}

func (p appProfile) channelKey() string { return appHMAC([]byte(p.appID), p.certMessage())[8:16] }

func appCanonical(params url.Values) string {
	keys := []string{"a", "appVersion", "chKey", "clientId", "deviceId", "et", "h5", "h5Token", "lang", "lat", "lon", "n4h5", "os", "postData", "requestId", "sid", "sp", "time", "ttid", "v"}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		value := params.Get(key)
		if value == "" {
			continue
		}
		if key == "postData" {
			digest := md5.Sum([]byte(value))
			h := hex.EncodeToString(digest[:])
			value = h[8:16] + h[:8] + h[24:32] + h[16:24]
		}
		parts = append(parts, key+"="+value)
	}
	return strings.Join(parts, "||")
}

func appEncrypt(key, nonce, body []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(append([]byte(nil), nonce...), nonce, body, nil)), nil
}

func appDecrypt(key []byte, value string) (json.RawMessage, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New("short app response")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(plain, []byte{0x1f, 0x8b}) {
		reader, err := gzip.NewReader(bytes.NewReader(plain))
		if err != nil {
			return nil, err
		}
		defer reader.Close()
		plain, err = io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
	}
	if !json.Valid(plain) {
		return nil, errors.New("invalid app response JSON")
	}
	return json.RawMessage(plain), nil
}

type AppClient struct {
	session AppSession
	http    *http.Client
	cfg     *config.Config
}

func NewApp(cfg *config.Config) (*AppClient, error) {
	session, err := LoadAppSession()
	if err != nil {
		return nil, fmt.Errorf("app session unavailable: run `orro login`: %w", err)
	}
	if session.SID == "" || session.Ecode == "" || session.InstallID == "" {
		return nil, ErrSession
	}
	return newAppClient(cfg, session), nil
}

func newAppClient(cfg *config.Config, session AppSession) *AppClient {
	if session.MobileURL == "" {
		session.MobileURL = appBootstrapURL
	}
	return &AppClient{session: session, cfg: cfg, http: &http.Client{Timeout: 5 * time.Second}}
}

func appRequestID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func appParams(session AppSession, action, version, requestID, timestamp, encrypted string) url.Values {
	p := smartLife
	params := url.Values{
		"a": {action}, "v": {version}, "clientId": {p.appID}, "os": {"Android"},
		"appVersion": {p.appVersion}, "channel": {p.channel}, "osSystem": {p.osSystem},
		"sdkVersion": {p.sdkVersion}, "deviceCoreVersion": {p.deviceCoreVersion}, "platform": {p.platform},
		"timeZoneId": {"UTC"}, "cp": {"gzip"}, "nd": {"1"}, "lang": {"en"}, "ttid": {p.ttid},
		"et": {p.et}, "chKey": {p.channelKey()}, "deviceId": {session.InstallID}, "time": {timestamp},
		"requestId": {requestID}, "postData": {encrypted}, "appRnVersion": {p.appRnVersion},
	}
	if p.businessDomain != "" {
		params.Set("bizDM", p.businessDomain)
	}
	if session.SID != "" {
		params.Set("sid", session.SID)
	}
	params.Set("sign", p.sign(appCanonical(params)))
	return params
}

func appResponseError(raw json.RawMessage) error {
	var envelope struct {
		Success   *bool  `json:"success"`
		ErrorCode string `json:"errorCode"`
		Code      string `json:"code"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return nil
	}
	code := envelope.ErrorCode
	if code == "" && envelope.Success != nil && !*envelope.Success {
		code = envelope.Code
	}
	if code == "" && (envelope.Success == nil || *envelope.Success) {
		return nil
	}
	upper := strings.ToUpper(code)
	if strings.Contains(upper, "SESSION") || strings.Contains(upper, "SID") || upper == "ILLEGAL_TOKEN" || upper == "USER_NOT_LOGIN" {
		return ErrSession
	}
	return fmt.Errorf("app error code %s", code)
}

func (c *AppClient) call(ctx context.Context, action, version string, payload any) (json.RawMessage, error) {
	c.cfg.Debug("app: action=" + action + " path=app")
	requestID, err := appRequestID()
	if err != nil {
		return nil, err
	}
	key := smartLife.deriveKey(requestID, c.session.Ecode)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	encrypted, err := appEncrypt(key, nonce, body)
	if err != nil {
		return nil, err
	}
	params := appParams(c.session, action, version, requestID, strconv.FormatInt(time.Now().Unix(), 10), encrypted)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.session.MobileURL, strings.NewReader(params.Encode()))
	if err != nil {
		return nil, errors.New("invalid app API URL")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("app request %s failed", action)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("app HTTP status %d", response.StatusCode)
	}
	var envelope struct {
		Result string `json:"result"`
	}
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if err := appResponseError(raw); err != nil {
		c.cfg.Debug("app: action=" + action + " path=app " + err.Error())
		return nil, err
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Result == "" {
		return nil, errors.New("invalid app response envelope")
	}
	result, err := appDecrypt(key, envelope.Result)
	if err != nil {
		return nil, errors.New("cannot decrypt app response")
	}
	if err := appResponseError(result); err != nil {
		c.cfg.Debug("app: action=" + action + " path=app " + err.Error())
		return nil, err
	}
	var inner struct {
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(result, &inner) != nil || inner.Result == nil {
		return nil, errors.New("app response has no result")
	}
	return inner.Result, nil
}

func (c *AppClient) DPGet(ctx context.Context, deviceID string) (map[string]any, error) {
	raw, err := c.call(ctx, "thing.m.device.dp.get", "2.0", map[string]any{"devId": deviceID})
	if err != nil {
		return nil, err
	}
	var status map[string]any
	if err := json.Unmarshal(raw, &status); err != nil {
		return nil, err
	}
	for dp, value := range status {
		if wrapped, ok := value.(map[string]any); ok {
			if bare, exists := wrapped["value"]; exists {
				status[dp] = bare
			}
		}
	}
	return status, nil
}

func (c *AppClient) DPPublish(ctx context.Context, deviceID string, dps map[string]any) error {
	encoded, err := json.Marshal(dps)
	if err != nil {
		return err
	}
	raw, err := c.call(ctx, "thing.m.device.dp.publish", "1.0", map[string]any{"devId": deviceID, "gwId": deviceID, "dps": string(encoded)})
	if err != nil {
		return err
	}
	var acknowledged bool
	if json.Unmarshal(raw, &acknowledged) != nil || !acknowledged {
		return errors.New("app publish was not acknowledged")
	}
	return nil
}

type AppHome struct {
	GID json.RawMessage `json:"gid"`
}
type AppDevice struct {
	DeviceID  string `json:"devId"`
	Name      string `json:"name"`
	ProductID string `json:"productId"`
	LocalKey  string `json:"localKey"`
}

func (c *AppClient) Homes(ctx context.Context) ([]AppHome, error) {
	raw, err := c.call(ctx, "thing.m.location.list", "2.1", map[string]any{})
	if err != nil {
		return nil, err
	}
	var homes []AppHome
	err = json.Unmarshal(raw, &homes)
	return homes, err
}

func (c *AppClient) Devices(ctx context.Context, gid json.RawMessage) ([]AppDevice, error) {
	raw, err := c.call(ctx, "m.life.my.group.device.list", "2.2", map[string]any{"gid": gid})
	if err != nil {
		return nil, err
	}
	var devices []AppDevice
	err = json.Unmarshal(raw, &devices)
	return devices, err
}
