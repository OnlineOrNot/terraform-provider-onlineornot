package client

import (
	"encoding/json"
	"fmt"
)

// Check represents an uptime check
type Check struct {
	ProjectID                    string            `json:"project_id,omitempty"`
	ID                           string            `json:"id,omitempty"`
	Name                         string            `json:"name"`
	URL                          string            `json:"url"`
	CheckType                    string            `json:"check_type,omitempty"`
	Status                       string            `json:"status,omitempty"`
	LastQueued                   string            `json:"last_queued,omitempty"`
	TestInterval                 int               `json:"test_interval,omitempty"`
	TextToSearchFor              string            `json:"text_to_search_for,omitempty"`
	ReminderAlertIntervalMinutes int               `json:"reminder_alert_interval_minutes"`
	ConfirmationPeriodSeconds    int               `json:"confirmation_period_seconds"`
	RecoveryPeriodSeconds        int               `json:"recovery_period_seconds"`
	Timeout                      int               `json:"timeout,omitempty"`
	Method                       string            `json:"method,omitempty"`
	Body                         string            `json:"body,omitempty"`
	Headers                      map[string]string `json:"headers,omitempty"`
	FollowRedirects              *bool             `json:"follow_redirects,omitempty"`
	VerifySSL                    *bool             `json:"verify_ssl,omitempty"`
	DomainExpiryAlerts           *bool             `json:"domain_expiry_alerts,omitempty"`
	CertificateExpiryAlerts      *bool             `json:"certificate_expiry_alerts,omitempty"`
	AuthUsername                 *string           `json:"auth_username,omitempty"`
	AuthPassword                 *string           `json:"auth_password,omitempty"`
	AlertPriority                string            `json:"alert_priority,omitempty"`
	Type                         string            `json:"type,omitempty"`
	Version                      string            `json:"version,omitempty"`
	Script                       string            `json:"script,omitempty"`
	TestRegions                  []string          `json:"test_regions,omitempty"`
	UserAlerts                   []string          `json:"user_alerts,omitempty"`
	SlackAlerts                  []string          `json:"slack_alerts,omitempty"`
	DiscordAlerts                []string          `json:"discord_alerts,omitempty"`
	TelegramAlerts               []string          `json:"telegram_alerts,omitempty"`
	PushoverAlerts               []string          `json:"pushover_alerts,omitempty"`
	WebhookAlerts                []string          `json:"webhook_alerts,omitempty"`
	OncallAlerts                 []string          `json:"oncall_alerts,omitempty"`
	IncidentIOAlerts             []string          `json:"incident_io_alerts,omitempty"`
	MicrosoftTeamsAlerts         []string          `json:"microsoft_teams_alerts,omitempty"`
	Assertions                   []Assertion       `json:"assertions,omitempty"`
}

// CheckPatch contains check fields accepted by PATCH plus operational state.
type CheckPatch struct {
	*Check
	Fields map[string]any `json:"-"`
	Paused *bool          `json:"paused,omitempty"`
	Muted  *bool          `json:"muted,omitempty"`
}

// checkRequest represents URL absence as JSON null, including on PATCH so a
// URL can be cleared when converting a URL-based check to a scripted check.
// Keep the response model's string URL for existing client consumers.
func checkRequest(check *Check) any {
	var url *string
	if check.URL != "" {
		url = &check.URL
	}
	return struct {
		*Check
		URL *string `json:"url"`
	}{Check: check, URL: url}
}

// Assertion represents a check assertion
type Assertion struct {
	Type       string `json:"type"`
	Property   string `json:"property"`
	Comparison string `json:"comparison"`
	Expected   string `json:"expected"`
}

// CreateCheck creates a new uptime check
func (c *Client) CreateCheck(check *Check) (*Check, error) {
	return c.CreateTypedCheck("", check)
}

// CreateTypedCheck creates a check using a typed check endpoint when kind is set.
func (c *Client) CreateTypedCheck(kind string, check *Check) (*Check, error) {
	path := "/v1/checks"
	if kind != "" {
		path = fmt.Sprintf("/v1/checks/%s", kind)
	}

	respBody, err := c.Post(path, checkRequest(check))
	if err != nil {
		return nil, err
	}

	var apiResp APIResponse[Check]
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if !apiResp.Success {
		if len(apiResp.Errors) > 0 {
			return nil, fmt.Errorf("API error: %s", apiResp.Errors[0].Message)
		}
		return nil, fmt.Errorf("API request failed")
	}

	return &apiResp.Result, nil
}

// GetCheck retrieves a check by ID
func (c *Client) GetCheck(id string) (*Check, error) {
	return c.GetTypedCheck("", id)
}

// GetTypedCheck retrieves a check using a typed check endpoint when kind is set.
func (c *Client) GetTypedCheck(kind string, id string) (*Check, error) {
	path := fmt.Sprintf("/v1/checks/%s", id)
	if kind != "" {
		path = fmt.Sprintf("/v1/checks/%s/%s", kind, id)
	}

	respBody, err := c.Get(path)
	if err != nil {
		return nil, err
	}

	var apiResp APIResponse[Check]
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if !apiResp.Success {
		if len(apiResp.Errors) > 0 {
			return nil, fmt.Errorf("API error: %s", apiResp.Errors[0].Message)
		}
		return nil, fmt.Errorf("API request failed")
	}

	return &apiResp.Result, nil
}

// UpdateCheck updates an existing check
func (c *Client) UpdateCheck(id string, check *CheckPatch) (*Check, error) {
	return c.UpdateTypedCheck("", id, check)
}

// UpdateTypedCheck updates a check using a typed check endpoint when kind is set.
func (c *Client) UpdateTypedCheck(kind string, id string, check *CheckPatch) (*Check, error) {
	path := fmt.Sprintf("/v1/checks/%s", id)
	payload := check
	if check.Check != nil {
		copy := *check.Check
		copy.ProjectID = ""
		patch := *check
		patch.Check = &copy
		payload = &patch
	}
	if kind != "" {
		path = fmt.Sprintf("/v1/checks/%s/%s", kind, id)
		if check.Check != nil {
			checkWithoutType := *payload.Check
			checkWithoutType.Type = ""
			payload = &CheckPatch{Check: &checkWithoutType, Paused: check.Paused, Muted: check.Muted}
		}
	}

	var request any = payload
	if payload.Check != nil {
		var url *string
		if payload.URL != "" {
			url = &payload.URL
		}
		request = struct {
			*CheckPatch
			URL *string `json:"url"`
		}{CheckPatch: payload, URL: url}
	}
	if check.Fields != nil {
		fields := configuredMonitorRequest(check.Fields, check.Paused, check.Muted)
		if kind != "" {
			delete(fields, "type")
		}
		request = fields
	}
	respBody, err := c.Patch(path, request)
	if err != nil {
		return nil, err
	}

	var apiResp APIResponse[Check]
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if !apiResp.Success {
		if len(apiResp.Errors) > 0 {
			return nil, fmt.Errorf("API error: %s", apiResp.Errors[0].Message)
		}
		return nil, fmt.Errorf("API request failed")
	}

	return &apiResp.Result, nil
}

// DeleteCheck deletes a check
func (c *Client) DeleteCheck(id string) error {
	return c.DeleteTypedCheck("", id)
}

// DeleteTypedCheck deletes a check using a typed check endpoint when kind is set.
func (c *Client) DeleteTypedCheck(kind string, id string) error {
	path := fmt.Sprintf("/v1/checks/%s", id)
	if kind != "" {
		path = fmt.Sprintf("/v1/checks/%s/%s", kind, id)
	}

	_, err := c.Delete(path)
	return err
}

// ListChecks retrieves all checks
func (c *Client) ListChecks() ([]Check, error) { return c.ListChecksInProject("") }

func (c *Client) ListChecksInProject(projectID string) ([]Check, error) {
	var projectIDs []string
	if projectID != "" {
		projectIDs = []string{projectID}
	}
	return c.ListChecksInProjects(projectIDs)
}

func (c *Client) ListChecksInProjects(projectIDs []string) ([]Check, error) {
	return listAll[Check](c, projectCollectionPath("/v1/checks", projectIDs))
}

// Copy selected configuration before adding PATCH-only operational fields.
func configuredMonitorRequest(configured map[string]any, paused, muted *bool) map[string]any {
	fields := make(map[string]any, len(configured)+2)
	for key, value := range configured {
		if key == "project_id" {
			continue
		}
		fields[key] = value
	}
	if paused != nil {
		fields["paused"] = *paused
	}
	if muted != nil {
		fields["muted"] = *muted
	}
	return fields
}
