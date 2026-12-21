package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

type certificateExpiryAPI struct {
	server *httptest.Server
	mu     sync.Mutex
	checks map[string]map[string]any
	// Request bodies by method, in arrival order.
	bodies map[string][]map[string]any
}

var certificateExpiryCheckTypes = map[string]string{"": "UPTIME", "uptime": "UPTIME", "browser": "BROWSER", "dns": "DNS", "tcp": "TCP"}

func certificateExpiryIsBrowser(check map[string]any) bool {
	script, _ := check["script"].(string)
	return check["check_type"] == "BROWSER" || script != ""
}

// Mirrors the API rules: the field is only accepted on uptime checks, and
// true requires an https URL. Explicit false is accepted on any uptime check.
func certificateExpiryTargetProblem(check map[string]any, input map[string]any) string {
	if _, sent := input["certificate_expiry_alerts"]; sent && check["check_type"] != "UPTIME" {
		return "Certificate expiry alerts are not available for this check type."
	}
	rawURL, _ := check["url"].(string)
	if alerts, _ := check["certificate_expiry_alerts"].(bool); alerts && !isHTTPSURL(rawURL) {
		return "Certificate expiry alerts need an https URL."
	}
	return ""
}

func newCertificateExpiryAPI(t *testing.T) *certificateExpiryAPI {
	t.Helper()
	api := &certificateExpiryAPI{checks: map[string]map[string]any{}, bodies: map[string][]map[string]any{}}
	api.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		defer api.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		segments := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1/checks"), "/")[1:]
		kind := ""
		if len(segments) > 0 {
			if _, ok := certificateExpiryCheckTypes[segments[0]]; ok && segments[0] != "" {
				kind, segments = segments[0], segments[1:]
			}
		}
		var input map[string]any
		if r.Method == "POST" || r.Method == "PATCH" {
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Error(err)
			}
			api.bodies[r.Method] = append(api.bodies[r.Method], input)
		}
		var id string
		switch {
		case r.Method == "POST" && len(segments) == 0:
			id = "check-fixture"
			if kind != "" {
				id = kind + "-fixture"
			}
			api.checks[id] = map[string]any{
				"id":                        id,
				"status":                    "UP",
				"check_type":                certificateExpiryCheckTypes[kind],
				"certificate_expiry_alerts": false,
				"domain_expiry_alerts":      false,
			}
		case len(segments) == 1 && api.checks[segments[0]] != nil:
			id = segments[0]
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method == "DELETE" {
			delete(api.checks, id)
			json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": id}})
			return
		}
		next := map[string]any{}
		for k, v := range api.checks[id] {
			next[k] = v
		}
		for k, v := range input {
			next[k] = v
		}
		if checkType, ok := input["type"].(string); ok {
			next["check_type"] = strings.TrimSuffix(checkType, "_CHECK")
		}
		if script, _ := next["script"].(string); script != "" {
			// Scripted checks store no timeout.
			next["timeout"] = nil
		}
		if certificateExpiryIsBrowser(next) {
			// A check that becomes a browser check stops watching its certificate.
			next["certificate_expiry_alerts"] = false
		}
		problem := certificateExpiryTargetProblem(next, input)
		if problem != "" {
			if r.Method == "POST" {
				delete(api.checks, id)
			}
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []map[string]any{{"code": 1002, "message": problem}}})
			return
		}
		api.checks[id] = next
		json.NewEncoder(w).Encode(map[string]any{"success": true, "result": next})
	}))
	return api
}

func (api *certificateExpiryAPI) lastBody(method string) map[string]any {
	api.mu.Lock()
	defer api.mu.Unlock()
	bodies := api.bodies[method]
	if len(bodies) == 0 {
		return nil
	}
	return bodies[len(bodies)-1]
}

func (api *certificateExpiryAPI) expectLastBody(method string, expected any) resource.TestCheckFunc {
	return func(*terraform.State) error {
		body := api.lastBody(method)
		if value, ok := body["certificate_expiry_alerts"]; !ok || value != expected {
			return fmt.Errorf("expected last %s to send certificate_expiry_alerts=%v, got %#v", method, expected, body)
		}
		return nil
	}
}

func (api *certificateExpiryAPI) expectLastBodyValues(method string, expected map[string]any) resource.TestCheckFunc {
	return func(*terraform.State) error {
		body := api.lastBody(method)
		for key, want := range expected {
			if got, ok := body[key]; !ok || got != want {
				return fmt.Errorf("expected last %s %s=%v, got %#v", method, key, want, body)
			}
		}
		return nil
	}
}

func (api *certificateExpiryAPI) expectNoCertificateExpiryAlerts(method string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if body := api.lastBody(method); body == nil {
			return fmt.Errorf("expected a %s request", method)
		} else if _, ok := body["certificate_expiry_alerts"]; ok {
			return fmt.Errorf("expected last %s to omit certificate_expiry_alerts, got %#v", method, body)
		}
		return nil
	}
}

func certificateExpiryConfig(baseURL, resourceType, target, setting string) string {
	return fmt.Sprintf(`
provider "onlineornot" {
 api_key = "loopback-only"
 base_url = %q
}
resource "onlineornot_%s" "test" {
 name = "certificate-expiry"
 %s
 %s
}`, baseURL, resourceType, target, setting)
}

// Omitted alerts default off on creation, explicit values reach PATCH, and
// omitting the attribute afterwards preserves the API value without a diff.
func TestCertificateExpiryAlertsLifecycle(t *testing.T) {
	target := `url = "https://api.example.com/health"`
	for _, resourceType := range []string{"check", "uptime_check"} {
		t.Run(resourceType, func(t *testing.T) {
			api := newCertificateExpiryAPI(t)
			defer api.server.Close()
			address := "onlineornot_" + resourceType + ".test"
			config := func(setting string) string {
				return certificateExpiryConfig(api.server.URL, resourceType, target, setting)
			}
			resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
				{
					Config: config(""),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(address, tfjsonpath.New("certificate_expiry_alerts"), knownvalue.Bool(false)),
					}},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
						api.expectLastBody("POST", false),
					),
				},
				{
					Config: config("certificate_expiry_alerts = true"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(address, tfjsonpath.New("certificate_expiry_alerts"), knownvalue.Bool(true)),
					}},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "true"),
						api.expectLastBody("PATCH", true),
					),
				},
				{Config: config(""), PlanOnly: true},
				{
					Config: config("certificate_expiry_alerts = false"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
						api.expectLastBody("PATCH", false),
					),
				},
			}})
		})
	}
}

// Alerts enabled in the dashboard are read back and kept while omitted.
func TestCertificateExpiryAlertsEnabledOutsideTerraform(t *testing.T) {
	api := newCertificateExpiryAPI(t)
	defer api.server.Close()
	address := "onlineornot_uptime_check.test"
	config := certificateExpiryConfig(api.server.URL, "uptime_check", `url = "https://api.example.com/health"`, "")
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{Config: config},
		{
			PreConfig: func() {
				api.mu.Lock()
				defer api.mu.Unlock()
				api.checks["uptime-fixture"]["certificate_expiry_alerts"] = true
			},
			Config:   config,
			PlanOnly: true,
		},
		{Config: config, Check: resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "true")},
	}})
}

// Explicit false is sent for HTTP uptime checks on create and update.
func TestCertificateExpiryAlertsHTTPExplicitFalseCreateAndUpdate(t *testing.T) {
	api := newCertificateExpiryAPI(t)
	defer api.server.Close()
	address := "onlineornot_uptime_check.test"
	config := func(name string) string {
		return strings.Replace(certificateExpiryConfig(api.server.URL, "uptime_check", `url = "http://api.example.com/health"`, "certificate_expiry_alerts = false"), `"certificate-expiry"`, fmt.Sprintf("%q", name), 1)
	}
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{
			Config: config("first"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
				api.expectLastBody("POST", false),
			),
		},
		{
			Config: config("renamed"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
				api.expectLastBody("PATCH", false),
			),
		},
	}})
}

// Switching an https check with alerts enabled to http plans false and clears
// alerts with the URL change in one PATCH.
func TestCertificateExpiryAlertsHTTPConversionWithInheritedAlerts(t *testing.T) {
	for name, setting := range map[string]string{"omitted": "", "explicit_false": "certificate_expiry_alerts = false"} {
		t.Run(name, func(t *testing.T) {
			api := newCertificateExpiryAPI(t)
			defer api.server.Close()
			address := "onlineornot_uptime_check.test"
			resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
				{Config: certificateExpiryConfig(api.server.URL, "uptime_check", `url = "https://api.example.com/health"`, "certificate_expiry_alerts = true")},
				{
					Config: certificateExpiryConfig(api.server.URL, "uptime_check", `url = "http://api.example.com/health"`, setting),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(address, tfjsonpath.New("certificate_expiry_alerts"), knownvalue.Bool(false)),
					}},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
						api.expectLastBodyValues("PATCH", map[string]any{
							"url":                       "http://api.example.com/health",
							"certificate_expiry_alerts": false,
						}),
					),
				},
			}})
		})
	}
}

// Enabling certificate alerts requires an uptime check with an https URL.
func TestCertificateExpiryAlertsRejectHTTPTarget(t *testing.T) {
	for _, resourceType := range []string{"check", "uptime_check"} {
		t.Run(resourceType, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{{
				Config:      certificateExpiryConfig("http://127.0.0.1:1", resourceType, `url = "http://api.example.com/health"`, "certificate_expiry_alerts = true"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Certificate\s+expiry\s+alerts\s+require\s+an\s+uptime\s+check\s+with\s+an\s+https\s+URL`),
			}}})
		})
	}
}

const certificateExpiryScript = "script = \"test('home', async () => {})\""

// Browser checks run scripts: onlineornot_browser_check has no attribute,
// and onlineornot_check rejects it, even false, for BROWSER_CHECK.
func TestCertificateExpiryAlertsUnavailableForBrowserChecks(t *testing.T) {
	t.Run("browser_check", func(t *testing.T) {
		resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{{
			Config:   certificateExpiryConfig("http://127.0.0.1:1", "browser_check", certificateExpiryScript, "certificate_expiry_alerts = false"),
			PlanOnly: true, ExpectError: regexp.MustCompile(`argument\s+named\s+"certificate_expiry_alerts"\s+is\s+not\s+expected`),
		}}})
	})
	for name, target := range map[string]string{"url": `url = "https://www.example.com/"`, "script": certificateExpiryScript} {
		t.Run("check_"+name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{{
				Config:   certificateExpiryConfig("http://127.0.0.1:1", "check", "type = \"BROWSER_CHECK\"\n "+target, "certificate_expiry_alerts = false"),
				PlanOnly: true, ExpectError: regexp.MustCompile(`Certificate\s+expiry\s+alerts\s+are\s+not\s+available\s+for\s+browser\s+checks`),
			}}})
		})
	}
}

// Browser check requests never carry the field.
func TestBrowserChecksOmitCertificateExpiryAlerts(t *testing.T) {
	t.Run("browser_check", func(t *testing.T) {
		api := newCertificateExpiryAPI(t)
		defer api.server.Close()
		address := "onlineornot_browser_check.test"
		resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
			{
				Config: certificateExpiryConfig(api.server.URL, "browser_check", `url = "https://www.example.com/"`, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(address, "certificate_expiry_alerts"),
					api.expectNoCertificateExpiryAlerts("POST"),
				),
			},
			{
				Config: certificateExpiryConfig(api.server.URL, "browser_check", certificateExpiryScript, ""),
				Check:  api.expectNoCertificateExpiryAlerts("PATCH"),
			},
		}})
	})
	t.Run("check", func(t *testing.T) {
		api := newCertificateExpiryAPI(t)
		defer api.server.Close()
		address := "onlineornot_check.test"
		resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{{
			Config: certificateExpiryConfig(api.server.URL, "check", "type = \"BROWSER_CHECK\"\n "+certificateExpiryScript, ""),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
				api.expectNoCertificateExpiryAlerts("POST"),
			),
		}}})
	})
}

// The API turns alerts off when a check becomes a browser check, so an
// omitted attribute plans false instead of keeping the prior true.
func TestCertificateExpiryAlertsTurnOffOnBrowserConversion(t *testing.T) {
	browsers := map[string]string{
		"script":   "type = \"BROWSER_CHECK\"\n " + certificateExpiryScript,
		"http_url": "type = \"BROWSER_CHECK\"\n url = \"http://www.example.com/\"",
	}
	for name, target := range browsers {
		t.Run(name, func(t *testing.T) {
			api := newCertificateExpiryAPI(t)
			defer api.server.Close()
			address := "onlineornot_check.test"
			browser := certificateExpiryConfig(api.server.URL, "check", target, "")
			resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
				{Config: certificateExpiryConfig(api.server.URL, "check", `url = "https://api.example.com/health"`, "certificate_expiry_alerts = true")},
				{
					Config: browser,
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(address, tfjsonpath.New("certificate_expiry_alerts"), knownvalue.Bool(false)),
					}},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
						api.expectNoCertificateExpiryAlerts("PATCH"),
					),
				},
				{Config: browser, PlanOnly: true},
			}})
		})
	}
}

// While the URL is unknown, the check may move to http and clear alerts, so
// an omitted setting plans unknown and resolves to false during apply.
func TestCertificateExpiryAlertsUnknownURLResolvesHTTP(t *testing.T) {
	api := newCertificateExpiryAPI(t)
	defer api.server.Close()
	address := "onlineornot_uptime_check.test"
	converted := certificateExpiryConfig(api.server.URL, "uptime_check", "url = terraform_data.settings.output.url", "") + `
resource "terraform_data" "settings" {
 input = { url = "http://api.example.com/health" }
}`
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{Config: certificateExpiryConfig(api.server.URL, "uptime_check", `url = "https://api.example.com/health"`, "certificate_expiry_alerts = true")},
		{
			Config: converted,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				plancheck.ExpectUnknownValue(address, tfjsonpath.New("certificate_expiry_alerts")),
			}},
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
				api.expectLastBodyValues("PATCH", map[string]any{
					"url":                       "http://api.example.com/health",
					"certificate_expiry_alerts": false,
				}),
			),
		},
		{Config: converted, PlanOnly: true},
	}})
}

// While the type is unknown the check may become a browser check, which
// turns alerts off, so an omitted setting plans unknown rather than true.
func TestCertificateExpiryAlertsUnknownWhileConversionUnresolved(t *testing.T) {
	api := newCertificateExpiryAPI(t)
	defer api.server.Close()
	address := "onlineornot_check.test"
	converted := certificateExpiryConfig(api.server.URL, "check", "type = terraform_data.settings.output.type\n url = \"https://api.example.com/health\"", "") + `
resource "terraform_data" "settings" {
 input = { type = "BROWSER_CHECK" }
}`
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{Config: certificateExpiryConfig(api.server.URL, "check", `url = "https://api.example.com/health"`, "certificate_expiry_alerts = true")},
		{
			Config: converted,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				plancheck.ExpectUnknownValue(address, tfjsonpath.New("certificate_expiry_alerts")),
			}},
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "type", "BROWSER_CHECK"),
				resource.TestCheckResourceAttr(address, "certificate_expiry_alerts", "false"),
				api.expectNoCertificateExpiryAlerts("PATCH"),
			),
		},
		{Config: converted, PlanOnly: true},
	}})
}
