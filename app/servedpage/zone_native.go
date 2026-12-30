//go:build !js

package servedpage

import (
	"os"
	"strings"
)

// localtime is the link to the file of the system's time zone; a variable for tests.
var localtime = "/etc/localtime"

// zone is the name of the person's time zone, such as "Europe/Paris": the one that $TZ
// names, and else the system's. It is "" when neither says. time.Local does not help, since
// it calls itself "Local".
func zone() string {
	if tz, ok := os.LookupEnv("TZ"); ok {
		if tz = strings.TrimPrefix(tz, ":"); tz == "" {
			return "UTC"
		} else if !strings.HasPrefix(tz, "/") {
			return tz
		}
		return zoneOf(tz)
	}
	file, err := os.Readlink(localtime)
	if err != nil {
		return "" // no link, such as on Windows
	}
	return zoneOf(file)
}

// zoneOf is the name of the zone that a file of the time zone database is about.
func zoneOf(file string) string {
	_, name, _ := strings.Cut(file, "zoneinfo/")
	return name
}
