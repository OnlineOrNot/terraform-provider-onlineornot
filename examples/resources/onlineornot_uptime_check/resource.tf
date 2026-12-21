resource "onlineornot_uptime_check" "api" {
  name = "API health check"
  url  = "https://api.example.com/health"

  method        = "GET"
  test_interval = 60
  timeout       = 10000
  test_regions = [
    "aws:us-east-1",
    "aws:eu-central-1",
  ]

  # Email alert recipients before example.com's registration expires.
  domain_expiry_alerts = true

  # Email alert recipients before the https certificate expires.
  certificate_expiry_alerts = true

  assertions = [
    {
      type       = "TEXT_BODY"
      property   = ""
      comparison = "CONTAINS"
      expected   = "ok"
    }
  ]
}
