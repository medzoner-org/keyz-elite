package localprofile

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"keyz-elite-400/internal/keyz"
)

const validDocument = `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"static","level":80}`

func TestExportShape(t *testing.T) {
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	raw, err := profile.Export()
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != validDocument {
		t.Fatalf("document = %s", raw)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != len(allowedFields) {
		t.Fatalf("champs = %d, attendu %d", len(fields), len(allowedFields))
	}
}

func TestRoundTripEverySupportedValue(t *testing.T) {
	for _, effect := range keyz.Effects() {
		for _, level := range []keyz.Brightness{0, 20, 40, 60, 80, 100} {
			profile := Profile{Name: "essai", Effect: Effect(effect.Name), Level: level}
			raw, err := profile.Export()
			if err != nil {
				t.Fatalf("%s/%d : %v", effect.Name, level, err)
			}
			got, err := Import(raw)
			if err != nil {
				t.Fatalf("%s/%d : %v", effect.Name, level, err)
			}
			if got != profile {
				t.Fatalf("%s/%d : roundtrip = %+v", effect.Name, level, got)
			}
		}
	}
}

func TestImportRefusesInvalidDocuments(t *testing.T) {
	for name, document := range map[string]string{
		"empty":              ``,
		"missing format":     `{"version":1,"name":"bureau","effect":"static","level":80}`,
		"missing version":    `{"format":"keyz-local-profile-v1","name":"bureau","effect":"static","level":80}`,
		"missing name":       `{"format":"keyz-local-profile-v1","version":1,"effect":"static","level":80}`,
		"missing effect":     `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","level":80}`,
		"missing level":      `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"static"}`,
		"null level":         `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"static","level":null}`,
		"unknown version":    `{"format":"keyz-local-profile-v1","version":2,"name":"bureau","effect":"static","level":80}`,
		"unknown field":      validDocument[:len(validDocument)-1] + `,"history":[]}`,
		"duplicate field":    validDocument[:len(validDocument)-1] + `,"\u006cevel":20}`,
		"invalid UTF-8":      strings.Replace(validDocument, "bureau", "bu\xffreau", 1),
		"bidi override":      strings.Replace(validDocument, "bureau", "bu\u202ereau", 1),
		"line separator":     strings.Replace(validDocument, "bureau", "bu\u2028reau", 1),
		"trailing document":  validDocument + ` {}`,
		"not an object":      `[1,2]`,
		"unsupported effect": `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"strobe","level":80}`,
		"unsupported level":  `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"static","level":50}`,
		"level out of range": `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"static","level":300}`,
		"level as string":    `{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"static","level":"80"}`,
		"blank name":         `{"format":"keyz-local-profile-v1","version":1,"name":" ","effect":"static","level":80}`,
		"long name":          fmt.Sprintf(`{"format":%q,"version":1,"name":%q,"effect":"static","level":80}`, Format, strings.Repeat("a", MaxNameBytes+1)),
		"control name":       fmt.Sprintf(`{"format":%q,"version":1,"name":"bu\nreau","effect":"static","level":80}`, Format),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Import([]byte(document)); err == nil {
				t.Fatalf("document accepté : %s", document)
			}
		})
	}
}

func TestImportRefusesHardwareBackup(t *testing.T) {
	backup := []byte(`{"format":"keyz-filaire-profile-v1","profile_hex":"5aa5"}`)
	_, err := Import(backup)
	if err == nil || !strings.Contains(err.Error(), "hardware backup") {
		t.Fatalf("hardware backup accepted: %v", err)
	}
}

func TestImportSizeLimit(t *testing.T) {
	padding := MaxBytes - len(validDocument)
	if padding < 0 {
		t.Fatalf("document de %d octets, maximum %d", len(validDocument), MaxBytes)
	}
	atLimit := []byte(validDocument + strings.Repeat(" ", padding))
	if _, err := Import(atLimit); err != nil {
		t.Fatalf("document à la limite : %v", err)
	}
	overLimit := append(atLimit, ' ')
	if _, err := Import(overLimit); err == nil {
		t.Fatal("document au-delà de la limite accepté")
	}
}

func TestExportRefusesInvalidProfile(t *testing.T) {
	for name, profile := range map[string]Profile{
		"empty name":         {Effect: "static", Level: 80},
		"long name":          {Name: Name(strings.Repeat("a", MaxNameBytes+1)), Effect: "static", Level: 80},
		"edge spaces":        {Name: " bureau", Effect: "static", Level: 80},
		"unsupported effect": {Name: "bureau", Effect: "strobe", Level: 80},
		"unsupported level":  {Name: "bureau", Effect: "static", Level: 50},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := profile.Export(); err == nil {
				t.Fatalf("profil accepté : %+v", profile)
			}
		})
	}
}

func TestNameBounds(t *testing.T) {
	atLimit := Name(strings.Repeat("a", MaxNameBytes))
	if err := atLimit.Validate(); err != nil {
		t.Fatalf("nom à la limite : %v", err)
	}
	raw, err := Profile{Name: atLimit, Effect: "static", Level: 80}.Export()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > MaxBytes {
		t.Fatalf("export de %d octets, maximum %d", len(raw), MaxBytes)
	}
	if _, err := Import(raw); err != nil {
		t.Fatalf("import de l’export : %v", err)
	}
}
