package kobo

import "strings"

// The sixth field in .kobo/version is a model UUID, not the serial number.
// Model IDs: https://pkg.go.dev/github.com/pgaskin/koboutils/v2/kobo#Device
var modelNames = map[string]string{
	"310": "Touch", "320": "Touch", "330": "Glo", "340": "Mini",
	"350": "Aura HD", "360": "Aura", "370": "Aura H2O", "371": "Glo HD",
	"372": "Touch 2.0", "373": "Aura ONE", "374": "Aura H2O Edition 2",
	"375": "Aura Edition 2", "376": "Clara HD", "377": "Forma",
	"378": "Aura H2O Edition 2", "379": "Aura Edition 2", "380": "Forma",
	"381": "Aura ONE Limited Edition", "382": "Nia", "383": "Sage",
	"384": "Libra H2O", "386": "Clara 2E", "387": "Elipsa", "388": "Libra 2",
	"389": "Elipsa 2E", "390": "Libra Colour", "391": "Clara BW", "393": "Clara Colour",
}

func modelName(version []byte, volume string) string {
	fields := strings.Split(string(version), ",")
	if len(fields) >= 6 {
		id, ok := strings.CutPrefix(strings.TrimSpace(fields[5]), "00000000-0000-0000-0000-000000000")
		if name := modelNames[id]; ok && name != "" {
			return "Kobo " + name
		}
	}
	return volume
}
