// Package desk provides high-level operations for a Tuya-based standing desk.
package desk

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"

	"github.com/yashiels/orro-cli/internal/config"
	"github.com/yashiels/orro-cli/internal/tuya"
)

// MovementCommands builds the DP command list for a given action.
// target is only used for "goto"; for "sit"/"stand" the preset map is consulted.
func MovementCommands(action string, cfg *config.Config, target string) ([]tuya.Command, error) {
	wake := tuya.Command{Code: "child_lock", Value: false}

	switch action {
	case "up":
		return []tuya.Command{
			wake,
			{Code: "move_down", Value: false},
			{Code: "move_up", Value: true},
		}, nil
	case "down":
		return []tuya.Command{
			wake,
			{Code: "move_up", Value: false},
			{Code: "move_down", Value: true},
		}, nil
	case "stop":
		return []tuya.Command{
			{Code: "move_up", Value: false},
			{Code: "move_down", Value: false},
		}, nil
	case "sit", "stand":
		preset, ok := cfg.Presets[action]
		if !ok {
			preset = "mem1"
		}
		return []tuya.Command{wake, {Code: "memory_location", Value: preset}}, nil
	case "goto":
		if target == "" {
			return nil, fmt.Errorf("goto: no target specified")
		}
		return []tuya.Command{wake, {Code: "memory_location", Value: target}}, nil
	default:
		return nil, fmt.Errorf("unknown movement action: %q", action)
	}
}

func Send(cfg *config.Config, commands []tuya.Command) (map[string]any, error) {
	return sendVia(cfg, commands, "")
}

func sendVia(cfg *config.Config, commands []tuya.Command, path string) (map[string]any, error) {
	var lanErr error
	if path != "app" {
		lan, err := tuya.NewLAN(cfg)
		if err == nil {
			err = lan.SendCodes(commands)
			lan.Close()
		}
		if err == nil {
			return map[string]any{"path": "lan", "result": "ok"}, nil
		}
		if path == "lan" {
			return nil, err
		}
		lanErr = err
	}
	app, err := tuya.NewApp(cfg)
	if err == nil {
		dps := make(map[string]any, len(commands))
		for _, command := range commands {
			dp, ok := cfg.LANDPs[command.Code]
			if !ok {
				return nil, fmt.Errorf("no DP mapping for code %q", command.Code)
			}
			dps[fmt.Sprint(dp)] = command.Value
		}
		err = app.DPPublish(context.Background(), cfg.DeviceID, dps)
	}
	if err != nil {
		if lanErr != nil {
			return nil, fmt.Errorf("LAN: %v; app: %w", lanErr, err)
		}
		return nil, err
	}
	return map[string]any{"path": "app", "result": "ok"}, nil
}

func GetStatus(cfg *config.Config) (map[string]any, error) {
	return statusVia(cfg, "")
}

func statusVia(cfg *config.Config, path string) (map[string]any, error) {
	var lanErr error
	if path != "app" {
		lan, err := tuya.NewLAN(cfg)
		if err == nil {
			status, statusErr := lan.Status()
			lan.Close()
			if statusErr == nil {
				return map[string]any{"path": "lan", "ip": lan.IP(), "version": lan.Version(), "status": status}, nil
			}
			err = statusErr
		}
		if path == "lan" {
			return nil, err
		}
		lanErr = err
	}
	app, err := tuya.NewApp(cfg)
	var status map[string]any
	if err == nil {
		status, err = app.DPGet(context.Background(), cfg.DeviceID)
	}
	if err != nil {
		if lanErr != nil {
			return nil, fmt.Errorf("LAN: %v; app: %w", lanErr, err)
		}
		return nil, err
	}
	return map[string]any{"path": "app", "status": status}, nil
}

func GetPresets(cfg *config.Config) (map[string]any, error) {
	result, err := GetStatus(cfg)
	if err != nil {
		return nil, err
	}
	status := extractStatus(result)
	if dps, ok := status["dps"].(map[string]any); ok {
		status = dps
	}
	if result["path"] == "lan" && (status[fmt.Sprint(cfg.LANDPs["memory_height"])] == nil || status[fmt.Sprint(cfg.LANDPs["memory_location"])] == nil) {
		appResult, err := statusVia(cfg, "app")
		if err != nil {
			cfg.Debug(fmt.Sprintf("presets: app status unavailable: %v", err))
		}
		for dp, value := range extractStatus(appResult) {
			status[dp] = value
		}
	}
	rawHeight, _ := status[fmt.Sprint(cfg.LANDPs["memory_height"])].(string)
	heights := decodeMemoryHeights(rawHeight)
	deviceCM := make(map[string]float64, len(heights))
	for k, v := range heights {
		deviceCM[k] = float64(v) / 10
	}
	var heightMM, heightCM any
	if h, ok := CurrentHeightMM(status, cfg, "lan"); ok {
		heightMM = h
		heightCM = float64(h) / 10
	}
	if rawHeight == "" {
		cfg.Info("device memory heights unavailable")
	}
	return map[string]any{
		"configured": cfg.Presets, "device": heights, "device_cm": deviceCM,
		"current_height_mm": heightMM, "current_height_cm": heightCM,
		"memory_location": status[fmt.Sprint(cfg.LANDPs["memory_location"])],
		"raw":             map[string]any{"memory_height": rawHeight},
	}, nil
}

func AnnotateHeight(result map[string]any, cfg *config.Config) {
	path, _ := result["path"].(string)
	status, ok := result["status"].(map[string]any)
	if !ok {
		return
	}
	if mm, found := CurrentHeightMM(status, cfg, path); found {
		result["height_mm"] = mm
		result["height_cm"] = float64(mm) / 10
	}
}

// CurrentHeightMM extracts the current height in mm from a status map.
func CurrentHeightMM(status map[string]any, cfg *config.Config, path string) (int, bool) {
	dpNum := cfg.LANDPs["height_display"]
	if dps, ok := status["dps"].(map[string]any); ok {
		status = dps
	}
	raw := status[fmt.Sprint(dpNum)]

	if raw == nil {
		return 0, false
	}

	switch v := raw.(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	default:
		return 0, false
	}
}

// decodeMemoryHeights decodes the base64-encoded memory slot heights.
// Format: 8 bytes, each pair of bytes is one memory slot height in mm (big-endian uint16).
func decodeMemoryHeights(raw string) map[string]int {
	if raw == "" {
		return map[string]int{}
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return map[string]int{}
	}
	heights := make(map[string]int, 4)
	for i := 0; i+1 < len(b) && i < 8; i += 2 {
		slot := i/2 + 1
		heights[fmt.Sprintf("mem%d", slot)] = int(binary.BigEndian.Uint16(b[i : i+2]))
	}
	return heights
}
