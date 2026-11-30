//go:build !(js && wasm)

package generater

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadCompetitionID(t *testing.T) {
	tests := []struct {
		in, want string
		wantErr  bool
	}{
		{"MyComp2026\n", "MyComp2026", false},
		{"  MyComp2026  \r\n", "MyComp2026", false},
		{"MyComp2026", "MyComp2026", false}, // no newline at the end
		{"\n", "", true},
		{"   \n", "", true},
		{"", "", true}, // end of input
	}
	for _, tt := range tests {
		got, err := readCompetitionID(strings.NewReader(tt.in))
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("readCompetitionID(%q) = %q, %v; want %q, error %v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

// wcifServer stands in for the WCA API.
func wcifServer(t *testing.T) (*Gen, *[]string) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		switch r.URL.Path {
		case "/OkComp2026":
			fmt.Fprint(w, `{"id":"OkComp2026","persons":[
				{"name":"Anna Smith","wcaUserId":1,"wcaId":"2015SMIT01","registrantId":1,"countryIso2":"US","gender":"f",
				 "registration":{"wcaRegistrationId":10,"eventIds":["333"],"status":"accepted","isCompeting":true},
				 "assignments":[{"activityId":1,"stationNumber":null,"assignmentCode":"competitor"}],
				 "personalBests":[{"eventId":"333","best":900,"worldRanking":1,"continentalRanking":1,"nationalRanking":1,"type":"single"}]},
				{"name":"Bea Brown","wcaUserId":2,"wcaId":null,"registrantId":2,"countryIso2":"TH","gender":"f","registration":null}],
				"events":[{"id":"333","rounds":[{"id":"333-r1","format":"a","cutoff":{"numberOfAttempts":2,"attemptResult":3000},"timeLimit":null,"advancementCondition":null}]}]}`)
		case "/Bad Json":
			fmt.Fprint(w, `{"id":`)
		case "/NoID":
			fmt.Fprint(w, `{"persons":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return &Gen{client: srv.Client(), wcifURL: srv.URL + "/%s"}, &paths
}

func TestGenerate(t *testing.T) {
	g, paths := wcifServer(t)

	t.Run("real-looking WCIF with fields of other types", func(t *testing.T) {
		res, err := g.Generate("  OkComp2026 ")
		if err != nil {
			t.Fatal(err)
		}
		f, _ := res.File("returner")
		if res.CompetitionID != "OkComp2026" || len(f.Rows) != 1 || f.Rows[0][2] != "Anna Smith" {
			t.Errorf("unexpected result %+v", res)
		}
	})

	errorTests := []struct{ id, errContains string }{
		{"NoSuchComp", "HTTP 404"},
		{"Bad Json", "parse wcif"},
		{"NoID", "no competition id"},
		{"   ", "no competition id entered"},
		{"https://www.worldcubeassociation.org/competitions/", "no competition id entered"},
	}
	for _, tt := range errorTests {
		if _, err := g.Generate(tt.id); err == nil || !strings.Contains(err.Error(), tt.errContains) {
			t.Errorf("Generate(%q) error = %v, want it to contain %q", tt.id, err, tt.errContains)
		}
	}

	t.Run("link to the competition's WCA page", func(t *testing.T) {
		res, err := g.Generate("https://www.worldcubeassociation.org/competitions/OkComp2026/registrations")
		if err != nil || res.CompetitionID != "OkComp2026" {
			t.Errorf("Generate(link) = %v, %v", res, err)
		}
	})

	// The blank ids are not sent.
	want := []string{"/OkComp2026", "/NoSuchComp", "/Bad%20Json", "/NoID", "/OkComp2026"}
	if !reflect.DeepEqual(*paths, want) {
		t.Errorf("requested paths = %v, want %v", *paths, want)
	}
}

func TestWritePDFFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.pdf")
	if err := writePDFFile(path, File{Name: "out.pdf", Rows: rowsNamed("Anna Smith")}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Errorf("written file is not a PDF (err %v)", err)
	}
	if err := writePDFFile(filepath.Join(dir, "missing", "out.pdf"), File{}); err == nil {
		t.Error("writing into a missing folder did not fail")
	}
}
