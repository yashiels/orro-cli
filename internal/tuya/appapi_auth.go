package tuya

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yashiels/orro-cli/internal/config"
)

type AppSession struct {
	SID       string `json:"sid"`
	Ecode     string `json:"ecode"`
	UID       string `json:"uid"`
	MobileURL string `json:"mobile_url"`
	InstallID string `json:"install_id"`
}

func appSessionPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "orro", "session.json"), nil
}

func LoadAppSession() (AppSession, error) {
	var session AppSession
	path, err := appSessionPath()
	if err != nil {
		return session, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return session, err
	}
	err = json.Unmarshal(raw, &session)
	return session, err
}

func (s AppSession) save() error {
	path, err := appSessionPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".session-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func NewAppLogin(cfg *config.Config) (*AppClient, error) {
	saved, err := LoadAppSession()
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if saved.InstallID == "" {
		var install [20]byte
		if _, err := rand.Read(install[:]); err != nil {
			return nil, err
		}
		saved.InstallID = hex.EncodeToString(install[:])
		if err := saved.save(); err != nil {
			return nil, err
		}
	}
	return newAppClient(cfg, AppSession{InstallID: saved.InstallID}), nil
}

func (c *AppClient) QRToken(ctx context.Context) (string, error) {
	raw, err := c.call(ctx, "thing.m.user.qr.token.create", "1.0", map[string]any{"countryCode": "27"})
	if err != nil {
		return "", err
	}
	var token string
	if json.Unmarshal(raw, &token) != nil || token == "" {
		return "", errors.New("invalid QR token response")
	}
	return token, nil
}

func (c *AppClient) WaitQR(ctx context.Context, token string) error {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("QR login timed out or cancelled: %w", ctx.Err())
		case <-ticker.C:
		}
		raw, err := c.call(ctx, "thing.m.user.qr.token.user.get", "1.0", map[string]any{"token": token})
		if err != nil {
			continue
		}
		var login struct {
			SID    string `json:"sid"`
			Ecode  string `json:"ecode"`
			UID    string `json:"uid"`
			Domain struct {
				MobileURL string `json:"mobileApiUrl"`
			} `json:"domain"`
		}
		c.cfg.Debug("QRSHAPE " + shapeOf(raw))
		if json.Unmarshal(raw, &login) != nil || login.SID == "" {
			continue
		}
		if login.Ecode == "" || login.UID == "" || login.Domain.MobileURL == "" {
			return errors.New("incomplete QR login session")
		}
		endpoint := strings.TrimRight(login.Domain.MobileURL, "/")
		if !strings.HasSuffix(endpoint, "/api.json") {
			endpoint += "/api.json"
		}
		if !strings.HasPrefix(endpoint, "https://") {
			return errors.New("invalid QR login API URL")
		}
		c.session.SID, c.session.Ecode, c.session.UID, c.session.MobileURL = login.SID, login.Ecode, login.UID, endpoint
		return c.session.save()
	}
}
