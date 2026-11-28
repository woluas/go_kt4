package order

import (
	"os"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	sample, err := os.ReadFile("../../model.json")
	if err != nil {
		t.Fatal(err)
	}
	if id, err := Validate(sample); err != nil || id != "b563feb7b2b84b6test" {
		t.Fatalf("Validate(sample) = %q, %v", id, err)
	}
	for name, payload := range map[string]string{
		"broken JSON":       `{`,
		"trailing value":    string(sample) + ` {}`,
		"array":             `[]`,
		"null":              `null`,
		"no nested data":    `{"order_uid":"test"}`,
		"invalid ID":        strings.Replace(string(sample), "b563feb7b2b84b6test", "bad/id", 1),
		"fractional amount": strings.Replace(string(sample), `"amount": 1817`, `"amount": 1.5`, 1),
		"invalid item":      strings.Replace(string(sample), `"name": "Mascaras"`, `"name": null`, 1),
		"too large":         strings.Repeat(" ", MaxSize+1),
		"invalid UTF-8":     string(sample) + "\xff",
	} {
		t.Run(name, func(t *testing.T) {
			if id, err := Validate([]byte(payload)); err == nil {
				t.Fatalf("accepted invalid payload with id %q", id)
			}
		})
	}
}
