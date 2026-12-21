package provider

import (
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const certificateExpiryAlertsDescription = "Whether to email the check's alert recipients 14, 7, 3 and 1 day before the TLS certificate served at the check's https URL expires, and when it expires. " +
	"Alerts go to the check's email alert recipients once per organization and host. " +
	"Only uptime checks with an https URL support this setting: the API rejects it for other targets. " +
	"Browser checks run scripts and don't support this setting: on onlineornot_check, omit it when type is BROWSER_CHECK. " +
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
	certificateExpiryAlertsTargetDetail  = "Only uptime checks with an https URL support certificate_expiry_alerts. Use an https:// URL, or set certificate_expiry_alerts = false while the check still uses https before changing the URL away from https."
)

const (
	certificateExpiryAlertsBrowserSummary = "Certificate expiry alerts are not available for browser checks"
	certificateExpiryAlertsBrowserDetail  = "Browser checks run scripts, so they have no https target certificate to watch. Omit certificate_expiry_alerts for browser checks."
)
