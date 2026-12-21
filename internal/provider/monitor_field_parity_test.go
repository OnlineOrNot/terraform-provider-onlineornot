package provider

import (
	"context"
	"testing"

	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
)

func requireSchemaFields(t *testing.T, resource frameworkresource.Resource, fields ...string) {
	t.Helper()
	var response frameworkresource.SchemaResponse
	resource.Schema(context.Background(), frameworkresource.SchemaRequest{}, &response)
	for _, field := range fields {
		if _, ok := response.Schema.Attributes[field]; !ok {
			t.Errorf("expected schema to include %q", field)
		}
	}
}

func TestMonitorSchemasIncludeOperationalState(t *testing.T) {
	for name, resource := range map[string]frameworkresource.Resource{
		"generic":   NewCheckResource(),
		"uptime":    NewUptimeCheckResource(),
		"browser":   NewBrowserCheckResource(),
		"dns":       NewDNSCheckResource(),
		"tcp":       NewTCPCheckResource(),
		"heartbeat": NewHeartbeatResource(),
	} {
		t.Run(name, func(t *testing.T) {
			requireSchemaFields(t, resource, "paused", "muted")
		})
	}
}

func TestCheckSchemasIncludeDomainExpiryAlerts(t *testing.T) {
	for name, resource := range map[string]frameworkresource.Resource{
		"generic": NewCheckResource(),
		"uptime":  NewUptimeCheckResource(),
		"dns":     NewDNSCheckResource(),
		"tcp":     NewTCPCheckResource(),
	} {
		t.Run(name, func(t *testing.T) {
			requireSchemaFields(t, resource, "domain_expiry_alerts")
		})
	}
}

// Browser checks run scripts, so they have no domain to watch.
func TestBrowserCheckSchemaOmitsDomainExpiryAlerts(t *testing.T) {
	resp := &frameworkresource.SchemaResponse{}
	NewBrowserCheckResource().Schema(context.Background(), frameworkresource.SchemaRequest{}, resp)
	if _, ok := resp.Schema.Attributes["domain_expiry_alerts"]; ok {
		t.Fatal("onlineornot_browser_check must not have domain_expiry_alerts")
	}
}

func TestCheckSchemasIncludeCertificateExpiryAlerts(t *testing.T) {
	for name, resource := range map[string]frameworkresource.Resource{
		"generic": NewCheckResource(),
		"uptime":  NewUptimeCheckResource(),
	} {
		t.Run(name, func(t *testing.T) {
			requireSchemaFields(t, resource, "certificate_expiry_alerts")
		})
	}
}

func TestNonHTTPSAndBrowserCheckSchemasOmitCertificateExpiryAlerts(t *testing.T) {
	for name, resource := range map[string]frameworkresource.Resource{
		"browser": NewBrowserCheckResource(),
		"dns":     NewDNSCheckResource(),
		"tcp":     NewTCPCheckResource(),
	} {
		t.Run(name, func(t *testing.T) {
			resp := &frameworkresource.SchemaResponse{}
			resource.Schema(context.Background(), frameworkresource.SchemaRequest{}, resp)
			if _, ok := resp.Schema.Attributes["certificate_expiry_alerts"]; ok {
				t.Fatalf("%s must not have certificate_expiry_alerts", name)
			}
		})
	}
}

func TestTypedMonitorAndHeartbeatSchemasIncludeMissingAlertChannels(t *testing.T) {
	requireSchemaFields(t, NewDNSCheckResource(), "pushover_alerts")
	requireSchemaFields(t, NewTCPCheckResource(), "pushover_alerts")
	requireSchemaFields(t, NewHeartbeatResource(), "telegram_alerts")
}
