package mygo

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"

	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

// onlyOrigins checks PageOptions.OnlyOrigins and its OriginProxy, and gives
// each origin its port. A page that the platform cannot hold to its origins
// is not made.
func onlyOrigins(b platform.Backend, o *PageOptions) ([]string, error) {
	origins := o.OnlyOrigins
	if o.OriginProxy != "" {
		if a, err := netip.ParseAddrPort(o.OriginProxy); err != nil || !a.Addr().IsLoopback() || a.Port() == 0 || len(origins) == 0 {
			return nil, fmt.Errorf("PageOptions.OriginProxy: %q is not a loopback address with a port, or there are no OnlyOrigins", o.OriginProxy)
		}
	}
	if len(origins) == 0 {
		return nil, nil
	}
	if l, ok := b.(platform.OriginLocker); !ok || !l.LocksOrigins() {
		return nil, fmt.Errorf("PageOptions.OnlyOrigins: %w", errors.ErrUnsupported)
	}
	out := make([]string, len(origins))
	for i, o := range origins {
		u, err := url.Parse(o)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || !validOriginHost(u.Hostname()) || u.String() != u.Scheme+"://"+u.Host {
			return nil, fmt.Errorf("PageOptions.OnlyOrigins: %q is not an origin, as http://preview.localhost:8080", o)
		}
		if u.Port() == "" {
			u.Host = u.Hostname() + map[string]string{"http": ":80", "https": ":443"}[u.Scheme]
		}
		out[i] = u.String()
	}
	return out, nil
}

// validOriginHost keeps the patterns of proxy rules out: "*" or "<local>"
// would name more than one host.
func validOriginHost(h string) bool {
	for _, r := range h {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '.' && r != '-' {
			return false
		}
	}
	return h != "" && h[0] != '.'
}
