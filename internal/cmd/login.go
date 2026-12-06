package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mdp/qrterminal/v3"
	"github.com/spf13/cobra"

	"github.com/yashiels/orro-cli/internal/config"
	"github.com/yashiels/orro-cli/internal/tuya"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use: "login", Short: "Log in with Smart Life and sync desk credentials", Args: cobra.NoArgs, RunE: runLogin,
	})
}

func runLogin(cmd *cobra.Command, _ []string) error {
	cfg, err := loadConfig(false)
	if err != nil {
		return err
	}
	client, err := tuya.NewAppLogin(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), 4*time.Minute)
	defer cancel()
	token, err := client.QRToken(ctx)
	if err != nil {
		return err
	}
	payload := "tuyaSmart--qrLogin?token=" + token
	fmt.Fprintln(cmd.ErrOrStderr(), "Scan with the Smart Life app and confirm login:")
	qrterminal.GenerateHalfBlock(payload, qrterminal.L, cmd.ErrOrStderr())
	fmt.Fprintln(cmd.ErrOrStderr(), payload)
	if err := client.WaitQR(ctx, token); err != nil {
		return err
	}
	homes, err := client.Homes(ctx)
	if err != nil {
		return err
	}
	var devices []tuya.AppDevice
	for _, home := range homes {
		found, err := client.Devices(ctx, home.GID)
		if err != nil {
			return err
		}
		devices = append(devices, found...)
	}
	path, changes, err := syncDevice(cfg, devices, flagConfig)
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Logged in. Synced %s (%s); local_key redacted.\n", path, strings.Join(changes, ", "))
	return nil
}

func syncDevice(cfg *config.Config, devices []tuya.AppDevice, path string) (string, []string, error) {
	unique := make(map[string]tuya.AppDevice)
	var ids []string
	for _, device := range devices {
		if device.DeviceID == "" {
			continue
		}
		if _, exists := unique[device.DeviceID]; !exists {
			ids = append(ids, device.DeviceID)
		}
		unique[device.DeviceID] = device
	}
	var matches []tuya.AppDevice
	var listing strings.Builder
	for _, id := range ids {
		device := unique[id]
		fmt.Fprintf(&listing, "\nname=%q devId=%q productId=%q", device.Name, device.DeviceID, device.ProductID)
		if cfg.ProductID == "" || cfg.ProductID == device.ProductID {
			matches = append(matches, device)
		}
	}
	if len(matches) != 1 {
		return "", nil, fmt.Errorf("cannot select exactly one device for product_id=%q; config unchanged:%s", cfg.ProductID, listing.String())
	}
	device := matches[0]
	if device.LocalKey == "" || device.ProductID == "" {
		return "", nil, fmt.Errorf("selected device has incomplete credentials; config unchanged")
	}
	var changes []string
	if cfg.DeviceID != device.DeviceID {
		changes = append(changes, "device_id changed")
	}
	if cfg.LocalKey != device.LocalKey {
		changes = append(changes, "local_key changed")
	}
	if cfg.ProductID != device.ProductID {
		changes = append(changes, "product_id changed")
	}
	if len(changes) == 0 {
		changes = append(changes, "credentials unchanged")
	}
	written, err := config.WriteConfigFile(map[string]any{
		"device_id": device.DeviceID, "local_key": device.LocalKey, "product_id": device.ProductID,
	}, path)
	return written, changes, err
}
