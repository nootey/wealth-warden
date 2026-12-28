package invoicr

import (
	"errors"
	"net/url"
)

// ValidateURL accepts private addresses, because invoicr normally runs next to the server.
func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("the URL must start with http:// or https://")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("the URL cannot contain a user, a query or a fragment")
	}
	return nil
}
