package nex

import (
	"net"
	"strings"

	nex "github.com/PretendoNetwork/nex-go/v2"
	nex_types "github.com/PretendoNetwork/nex-go/v2/types"
)

// parseLooseStationURL parses a station URL that may have no scheme.
//
// nn::nex formats a StationURL whose URL type is unset as a bare "key=value;..." string
// (nex-go's StationURL.Format does the same), and the WSC client sends the targetList and
// stationToProbe of NATTraversal::RequestProbeInitiationExt in that form, for example
// "CID=0;PID=0;RVCID=3;natf=0;natm=0;probeinit=0;sid=0;stream=0;type=0". nex-go's Parse
// only accepts "scheme:/...", so parsing the bare string directly yields no parameters.
func parseLooseStationURL(raw string) nex_types.StationURL {
	if !strings.Contains(raw, ":/") {
		raw = "prudp:/" + raw
	}

	return nex_types.NewStationURL(nex_types.NewString(raw))
}

// withStationAddress returns raw with "address=<ip>" set when it has no address,
// keeping the client's own formatting otherwise (no scheme is added or removed).
func withStationAddress(raw, ip string) string {
	if ip == "" {
		return raw
	}

	standard, custom, hasCustom := strings.Cut(raw, "#")

	prefix, body := "", standard
	if i := strings.Index(standard, ":/"); i >= 0 {
		prefix, body = standard[:i+2], standard[i+2:]
	}

	fields := make([]string, 0, 12)
	for _, field := range strings.Split(body, ";") {
		if field == "" {
			continue
		}

		key, value, _ := strings.Cut(field, "=")
		if key == "address" {
			if value != "" {
				return raw
			}

			continue // drop an empty address and set it below
		}

		fields = append(fields, field)
	}

	fields = append(fields, "address="+ip)

	out := prefix + strings.Join(fields, ";")
	if hasCustom {
		out += "#" + custom
	}

	return out
}

// connectionIP returns the IP address the server sees a connection coming from.
func connectionIP(connection *nex.PRUDPConnection) string {
	switch address := connection.Address().(type) {
	case *net.UDPAddr:
		return address.IP.String()
	case *net.TCPAddr:
		return address.IP.String()
	}

	return ""
}
