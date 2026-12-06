package payment

import (
	"net/http"
	"time"
)

// paymentHTTPClient (plan 399b): payment gateway calls are bounded — the
// default client has no timeout, so a hung gateway kept the request
// goroutine and its socket forever.
var paymentHTTPClient = &http.Client{Timeout: 20 * time.Second}
