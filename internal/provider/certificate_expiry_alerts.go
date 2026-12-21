package provider

import (
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const certificateExpiryAlertsDescription = "Whether to email the check's alert recipients 14, 7, 3 and 1 day before the TLS certificate served at the check's https URL expires, and when it expires. " +
	"Alerts go to the check's email alert recipients once per organization and host. " +
	"True requires an uptime check with an https URL; false is accepted on uptime checks. " +
	"Not available on browser, DNS or TCP checks: on onlineornot_check, omit it when type is BROWSER_CHECK. " +
	"Defaults to false on creation; omitting it on updates preserves the current setting."

// The default applies only on creation: preserveCheckConfiguration turns it
// into a creation default and preserves the prior value on omitted updates.
func certificateExpiryAlertsAttribute() schema.BoolAttribute {
	return schema.BoolAttribute{
		Optional:            true,
		Computed:            true,
		Description:         certificateExpiryAlertsDescription,
		MarkdownDescription: certificateExpiryAlertsDescription,
		Default:             booldefault.StaticBool(false),
	}
}

// The API always reports the setting; absence means alerts are off.
func certificateExpiryAlertsValue(value *bool) types.Bool {
	return types.BoolValue(value != nil && *value)
}

func isHTTPSURL(raw string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "https://")
}

const (
	certificateExpiryAlertsTargetSummary = "Certificate expiry alerts require an uptime check with an https URL"
	certificateExpiryAlertsTargetDetail  = "Set certificate_expiry_alerts to true only on an uptime check with an https URL."
)

const (
	certificateExpiryAlertsBrowserSummary = "Certificate expiry alerts are not available for browser checks"
	certificateExpiryAlertsBrowserDetail  = "Browser checks run scripts, so they have no https target certificate to watch. Omit certificate_expiry_alerts for browser checks."
)
