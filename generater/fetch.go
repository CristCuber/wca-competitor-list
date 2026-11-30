//go:build !(js && wasm)

// The browser build (cmd/wasm) downloads the WCIF with the browser's fetch
// and has no terminal or files, so this part is left out of it: that keeps
// Go's HTTP and TLS code out of app.wasm.

package generater

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Gen struct {
	client  *http.Client
	wcifURL string // with %s for the competition id
}

func NewGenerater() *Gen {
	return &Gen{client: &http.Client{Timeout: 30 * time.Second}, wcifURL: wcifURL}
}

// Generate downloads the public WCIF of a competition and builds its check-in
// files. id may also be a link to the competition's WCA page.
func (g *Gen) Generate(id string) (*Result, error) {
	id = ParseCompetitionID(id)
	if id == "" {
		return nil, ErrNoID
	}
	resp, err := g.client.Get(fmt.Sprintf(g.wcifURL, url.PathEscape(id)))
	if err != nil {
		return nil, fmt.Errorf("call wcif: %w", err)
	}
	defer resp.Body.Close()
	return ParseWCIF(id, resp.StatusCode, resp.Body)
}

// GenerateNameList asks for a competition id on the terminal and writes the
// check-in PDFs next to the executable.
func (g *Gen) GenerateNameList() error {
	id, err := readCompetitionID(os.Stdin)
	if err != nil {
		return err
	}
	res, err := g.Generate(id)
	if err != nil {
		return err
	}
	fmt.Println("this competition is " + res.CompetitionID)
	for _, n := range res.NameIssues {
		fmt.Printf("++++++++ [error] competitor %d has wrong name: %s. %s (%s)\n", n.RegistrantID, n.Name, n.Problem, n.Fix)
	}
	if len(res.NameIssues) > 0 {
		fmt.Println("These competitors are left out of the files: fix their names on the WCA website and run again.")
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find executable folder: %w", err)
	}
	for _, f := range res.Files {
		if err := writePDFFile(filepath.Join(filepath.Dir(exePath), f.Name), f); err != nil {
			return fmt.Errorf("write %s: %w", f.Name, err)
		}
	}
	return nil
}

func readCompetitionID(r io.Reader) (string, error) {
	fmt.Print("Enter competition id: ")
	sc := bufio.NewScanner(r)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return "", fmt.Errorf("read competition id: %w", err)
		}
	}
	id := strings.TrimSpace(sc.Text())
	if id == "" {
		return "", ErrNoID
	}
	return id, nil
}

func writePDFFile(path string, f File) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := WritePDF(out, f); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
