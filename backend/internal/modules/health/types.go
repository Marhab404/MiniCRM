package health

// Status represents the health state of the service.
type Status string

const (
	// StatusOK indicates the service is healthy and ready to serve requests.
	StatusOK Status = "ok"
)

// Report is the read model returned by the health query.
type Report struct {
	Status      Status `json:"status"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Timestamp   string `json:"timestamp"`
}
