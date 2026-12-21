package client

import (
	"encoding/json"
	"testing"
)

func boolPointer(value bool) *bool { return &value }

func payloadMap(t *testing.T, value any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("failed to marshal payload: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatalf("failed to decode payload: %v", err)
	}
	return payload
}

func requireNoOperationalState(t *testing.T, payload map[string]any) {
	t.Helper()
	for _, field := range []string{"paused", "muted"} {
		if _, ok := payload[field]; ok {
			t.Errorf("create payload must not contain %q: %#v", field, payload)
		}
	}
}

func requireSingleOperationalState(t *testing.T, payload map[string]any, field string, value bool) {
	t.Helper()
	if payload[field] != value {
		t.Errorf("expected %s=%v, got %#v", field, value, payload[field])
	}
	other := "muted"
	if field == "muted" {
		other = "paused"
	}
	if _, ok := payload[other]; ok {
		t.Errorf("PATCH payload cannot contain both operational fields: %#v", payload)
	}
}

func requireOnlyOperationalState(t *testing.T, value any, field string, expected bool) {
	t.Helper()
	payload := payloadMap(t, value)
	requireSingleOperationalState(t, payload, field, expected)
	if len(payload) != 1 {
		t.Errorf("operational state PATCH must not replay configuration fields: %#v", payload)
	}
}

func TestCheckCreateAndPatchPayloadsSeparateOperationalState(t *testing.T) {
	check := &Check{Name: "API", URL: "https://example.com"}
	requireNoOperationalState(t, payloadMap(t, check))
	requireSingleOperationalState(t, payloadMap(t, &CheckPatch{Check: check, Paused: boolPointer(true)}), "paused", true)
	requireOnlyOperationalState(t, &CheckPatch{Muted: boolPointer(false)}, "muted", false)
}

func TestTypedCheckPayloadsIncludePushoverOnlyOnSupportedBasePayload(t *testing.T) {
	dns := &DNSCheck{Name: "DNS", DNSDomain: "example.com", DNSRecordType: "A", PushoverAlerts: []string{"push-1"}}
	tcp := &TCPCheck{Name: "TCP", TCPHostname: "example.com", TCPPort: 443, PushoverAlerts: []string{"push-2"}}

	for name, test := range map[string]struct {
		create any
		patch  any
		alert  string
	}{
		"dns": {dns, &DNSCheckPatch{DNSCheck: dns, Muted: boolPointer(true)}, "push-1"},
		"tcp": {tcp, &TCPCheckPatch{TCPCheck: tcp, Paused: boolPointer(true)}, "push-2"},
	} {
		t.Run(name, func(t *testing.T) {
			create := payloadMap(t, test.create)
			requireNoOperationalState(t, create)
			alerts, ok := create["pushover_alerts"].([]any)
			if !ok || len(alerts) != 1 || alerts[0] != test.alert {
				t.Errorf("expected pushover alert %q, got %#v", test.alert, create["pushover_alerts"])
			}
			patch := payloadMap(t, test.patch)
			if name == "tcp" {
				requireSingleOperationalState(t, patch, "paused", true)
			} else {
				requireSingleOperationalState(t, patch, "muted", true)
			}
		})
	}

	requireOnlyOperationalState(t, &DNSCheckPatch{Paused: boolPointer(false)}, "paused", false)
	requireOnlyOperationalState(t, &TCPCheckPatch{Muted: boolPointer(false)}, "muted", false)
}

func TestCheckPayloadsDistinguishDisabledFromOmittedDomainExpiryAlerts(t *testing.T) {
	for name, test := range map[string]struct {
		value    *bool
		expected any
		present  bool
	}{
		"omitted":  {nil, nil, false},
		"disabled": {boolPointer(false), false, true},
		"enabled":  {boolPointer(true), true, true},
	} {
		t.Run(name, func(t *testing.T) {
			for kind, payload := range map[string]any{
				"check": &Check{Name: "API", URL: "https://example.com", DomainExpiryAlerts: test.value},
				"dns":   &DNSCheck{Name: "DNS", DNSDomain: "example.com", DNSRecordType: "A", DomainExpiryAlerts: test.value},
				"tcp":   &TCPCheck{Name: "TCP", TCPHostname: "example.com", TCPPort: 443, DomainExpiryAlerts: test.value},
			} {
				value, ok := payloadMap(t, payload)["domain_expiry_alerts"]
				if ok != test.present || value != test.expected {
					t.Errorf("%s: expected domain_expiry_alerts present=%v value=%v, got present=%v value=%#v", kind, test.present, test.expected, ok, value)
				}
			}
		})
	}
}

func TestCheckPayloadsDistinguishDisabledFromOmittedCertificateExpiryAlerts(t *testing.T) {
	for name, test := range map[string]struct {
		value    *bool
		expected any
		present  bool
	}{
		"omitted":  {nil, nil, false},
		"disabled": {boolPointer(false), false, true},
		"enabled":  {boolPointer(true), true, true},
	} {
		t.Run(name, func(t *testing.T) {
			payload := &Check{Name: "API", URL: "https://example.com", CertificateExpiryAlerts: test.value}
			value, ok := payloadMap(t, payload)["certificate_expiry_alerts"]
			if ok != test.present || value != test.expected {
				t.Errorf("check: expected certificate_expiry_alerts present=%v value=%v, got present=%v value=%#v", test.present, test.expected, ok, value)
			}
		})
	}
}

func TestHeartbeatCreateAndPatchPayloadsSeparateOperationalState(t *testing.T) {
	heartbeat := &Heartbeat{Name: "Cron", GracePeriod: 60, TelegramAlerts: []string{"telegram-1"}}
	create := payloadMap(t, heartbeat)
	requireNoOperationalState(t, create)
	alerts, ok := create["telegram_alerts"].([]any)
	if !ok || len(alerts) != 1 || alerts[0] != "telegram-1" {
		t.Errorf("expected Telegram alert in create payload, got %#v", create["telegram_alerts"])
	}

	patch := payloadMap(t, &HeartbeatPatch{Heartbeat: heartbeat, Muted: boolPointer(true)})
	requireSingleOperationalState(t, patch, "muted", true)
	requireOnlyOperationalState(t, &HeartbeatPatch{Paused: boolPointer(false)}, "paused", false)
}
