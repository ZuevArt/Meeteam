package hackathonradar

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestDescriptionReferencesAcrossFlightChunks(t *testing.T) {
	// Use UTF-8, HTML and an embedded record-looking line; lengths are bytes.
	description := "<p>Создайте помощника для горожан.</p>\n99:T10,not a real record\n<p>Build accessible tools.</p>"
	stream := fmt.Sprintf("64:T%x,%s", len(description), description) + "\n0:" + `{"data":[{"title":"Useful event","description":"$64","description_plain_text":null}],"pagination":{"page":1,"totalPages":1}}`
	body := ""
	r := []rune(stream)
	for _, chunk := range []string{string(r[:5]), string(r[5:28]), string(r[28:])} {
		encoded, _ := json.Marshal(chunk)
		body += `<script>self.__next_f.push([1,` + string(encoded) + `])</script>`
	}
	page, err := parseDatabaseHTML([]byte(body))
	if err != nil || len(page.Events) != 1 || page.Events[0].Description != description {
		t.Fatal(page, err)
	}
}
func TestMissingFlightDescriptionIsReported(t *testing.T) {
	stream := `0:{"data":[{"title":"An event","description":"$ab"}],"pagination":{"page":1,"totalPages":1}}`
	encoded, _ := json.Marshal(stream)
	_, err := parseDatabaseHTML([]byte(`<script>self.__next_f.push([1,` + string(encoded) + `])</script>`))
	if err == nil || !strings.Contains(err.Error(), "unresolved description") {
		t.Fatal(err)
	}
}
