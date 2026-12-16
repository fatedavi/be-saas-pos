// Package adapter holds clients for external services (HTTP / gRPC APIs).
//
// Example:
//
//	type someServiceAdapter struct {
//		host   string
//		client *http.Client
//	}
//
//	func NewSomeServiceAdapter(host string) someServiceAdapter {
//		return someServiceAdapter{host: host, client: &http.Client{Timeout: 10 * time.Second}}
//	}
package adapter
