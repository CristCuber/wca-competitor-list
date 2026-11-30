package generater

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jung-kurt/gofpdf"
)

//go:embed fonts/NotoSans-Regular.ttf
var notoSans []byte

//go:embed fonts/NotoSans-Bold.ttf
var notoSansBold []byte

const (
	wcifURL = "https://www.worldcubeassociation.org/api/v0/competitions/%s/wcif/public"
	font    = "NotoSans"
)

var (
	Columns     = []string{"ID", "WCA ID", "Name", "Gender", "Country", "Sign", "Remark"}
	columnWidth = []float64{10, 25, 65, 15, 15, 15, 45}
)

const nameCol, remarkCol = 2, 6

// File is one check-in PDF: its rows and the name it is saved under.
type File struct {
	Key   string // used in URLs, e.g. "first-timer"
	Label string // shown to people, e.g. "First-timer"
	Name  string // e.g. "MyComp2026-check-in-first-timer.pdf"
	Rows  [][]string
}

// NameIssue is a first-timer whose name is not in the WCA format. They are
// left out of the check-in files until the name is fixed on the WCA website.
type NameIssue struct {
	RegistrantID int
	Name         string
	Problem      string
	Fix          string
}

// Result holds the check-in files of a competition and the first-timers
// whose name has to be fixed first.
type Result struct {
	CompetitionID string
	Files         []File
	NameIssues    []NameIssue
}

// CompetitionURL is the competition's page on the WCA website.
func (r *Result) CompetitionURL() string {
	return "https://www.worldcubeassociation.org/competitions/" + url.PathEscape(r.CompetitionID)
}

// RegistrationsURL is the WCA page where the competition's organizers and
// Delegates edit its registrations, and so the competitors' names.
func (r *Result) RegistrationsURL() string {
	return r.CompetitionURL() + "/edit/registrations"
}

// PreviewFile is the file to show first: the one with the given key if it
// has competitors, else the first file that has any, else the first file.
func (r *Result) PreviewFile(key string) File {
	if f, ok := r.File(key); ok && len(f.Rows) > 0 {
		return f
	}
	for _, f := range r.Files {
		if len(f.Rows) > 0 {
			return f
		}
	}
	return r.Files[0]
}

// ParseCompetitionID takes what a person typed: a competition id, or a link
// to the competition's WCA page (any page under it), whose id it returns.
func ParseCompetitionID(s string) string {
	s = strings.TrimSpace(s)
	const marker = "/competitions/"
	if i := strings.Index(s, marker); i >= 0 {
		s = s[i+len(marker):]
		if j := strings.IndexAny(s, "/?#"); j >= 0 {
			s = s[:j]
		}
	}
	return s
}

// File returns the file with the given key.
func (r *Result) File(key string) (File, bool) {
	for _, f := range r.Files {
		if f.Key == key {
			return f, true
		}
	}
	return File{}, false
}

// ErrNoID is returned when no competition id was entered.
var ErrNoID = errors.New("no competition id entered")

// WCIFURL is the address of a competition's public WCIF.
func WCIFURL(id string) string {
	return fmt.Sprintf(wcifURL, url.PathEscape(id))
}

// ParseWCIF builds the check-in files of a competition from the answer to
// a request for its public WCIF: the HTTP status and the body.
func ParseWCIF(id string, status int, body io.Reader) (*Result, error) {
	if status != 200 {
		return nil, fmt.Errorf("cannot get wcif of %q (HTTP %d): check the competition id", id, status)
	}
	var comp Competition
	if err := json.NewDecoder(body).Decode(&comp); err != nil {
		return nil, fmt.Errorf("parse wcif: %w", err)
	}
	if comp.ID == "" {
		return nil, fmt.Errorf("wcif of %q has no competition id", id)
	}
	return build(&comp), nil
}

// build sorts the accepted competitors by name and puts each one in one of
// the three check-in lists. Only first-timers' names are validated.
func build(comp *Competition) *Result {
	persons := comp.Persons
	sort.SliceStable(persons, func(i, j int) bool {
		return strings.ToLower(persons[i].Name) < strings.ToLower(persons[j].Name)
	})

	var firstTimers, returners [][]string
	var issues []NameIssue
	for _, p := range persons {
		if p.Registration.Status != "accepted" {
			continue
		}
		row := []string{strconv.Itoa(p.RegistrantID), p.WCAID, englishName(p.Name), genderLabel(p.Gender), p.CountryISO2, "", ""}

		if p.WCAID != "" {
			returners = append(returners, row)
			continue
		}
		if issue := checkName(p.Name); issue != nil {
			issues = append(issues, NameIssue{RegistrantID: p.RegistrantID, Name: p.Name, Problem: issue.problem, Fix: issue.fix})
			continue
		}
		row[remarkCol] = p.Registration.AdminNote
		firstTimers = append(firstTimers, row)
	}

	file := func(key, label string, rows [][]string) File {
		return File{Key: key, Label: label, Name: comp.ID + "-check-in-" + key + ".pdf", Rows: rows}
	}
	return &Result{
		CompetitionID: comp.ID,
		Files: []File{
			file("first-timer", "First-timer", firstTimers),
			file("returner", "Returner", returners),
		},
		NameIssues: issues,
	}
}

func genderLabel(g string) string {
	switch g {
	case "m":
		return "Male"
	case "f":
		return "Female"
	}
	return "Other"
}

// englishName drops the local name: "Somchai Jaidee (สมชาย ใจดี)" -> "Somchai Jaidee".
func englishName(name string) string {
	english, _, _ := strings.Cut(name, " (")
	return strings.TrimSpace(english)
}

type nameIssue struct {
	problem string
	fix     string
}

var (
	issueNoSpace     = nameIssue{"No space between English and local name", "Put a space before the local name in brackets, e.g. Somchai Jaidee (สมชาย ใจดี)"}
	issueNoSurname   = nameIssue{"No surname", "Add the surname after the first name"}
	issueDoubleSpace = nameIssue{"Double space in the name", "Remove the extra space"}
	issueNoEnglish   = nameIssue{"No English name", "Write the name in English letters, with the local name in brackets after it"}
	issueFormat      = nameIssue{"Incorrect capitalization", "Start every word of the name with a capital letter, e.g. Somchai Jaidee"}
)

// checkName returns what is wrong with a WCA name, or nil if it is fine.
func checkName(name string) *nameIssue {
	english := englishName(name)
	switch {
	case strings.Contains(english, "("):
		return &issueNoSpace
	case !strings.Contains(english, " "):
		return &issueNoSurname
	case strings.Contains(name, "  "):
		return &issueDoubleSpace
	case !isLatin(english):
		return &issueNoEnglish
	case !isCapitalized(english):
		return &issueFormat
	}
	return nil
}

// isLatin reports whether s has letters and all of them are Latin
// (accents such as Vietnamese ones included).
func isLatin(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			if !unicode.Is(unicode.Latin, r) {
				return false
			}
			hasLetter = true
		}
	}
	return hasLetter
}

// isCapitalized reports whether every word starts with an upper-case letter.
func isCapitalized(s string) bool {
	for _, word := range strings.Fields(s) {
		if r, _ := utf8.DecodeRuneInString(word); !unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

func firstLetter(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(r))
}

// WritePDF renders a check-in file as an A4 PDF.
func WritePDF(w io.Writer, f File) error {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes(font, "", notoSans)
	pdf.AddUTF8FontFromBytes(font, "B", notoSansBold)
	// PDF viewers show the title, which matters when the PDF has no file
	// name of its own (the browser version shows it from a blob: URL).
	pdf.SetTitle(f.Name, true)

	pdf.SetHeaderFunc(func() {
		pdf.SetY(10)
		pdf.SetFont(font, "", 7)
		pdf.Cell(0, 10, f.Name)
		pdf.Ln(12)

		pdf.SetFont(font, "B", 10)
		pdf.SetFillColor(189, 189, 189)
		for i, col := range Columns {
			pdf.CellFormat(columnWidth[i], 10, col, "1", 0, "C", true, 0, "")
		}
		pdf.Ln(-1)
	})
	pdf.SetFooterFunc(func() {
		pdf.SetY(-15)
		pdf.SetFont(font, "", 9)
		pdf.CellFormat(0, 10, "Page "+strconv.Itoa(pdf.PageNo()), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	const rowHeight = 7
	_, pageHeight := pdf.GetPageSize()
	_, bottomMargin := pdf.GetAutoPageBreak()
	perPage := int(math.Floor((pageHeight - bottomMargin - pdf.GetY()) / rowHeight))

	pdf.SetFont(font, "", 9)
	nameRow := 0
	for p, page := range pageLines(f.Rows, perPage) {
		if p > 0 {
			pdf.AddPage()
		}
		for _, l := range page {
			if l.row == nil {
				pdf.SetFillColor(222, 222, 222)
				pdf.CellFormat(0, rowHeight, l.letter, "1", 0, "", true, 0, "")
				pdf.Ln(-1)
				continue
			}
			if nameRow%2 == 0 {
				pdf.SetFillColor(243, 243, 243)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			nameRow++
			for j, cell := range l.row {
				pdf.CellFormat(columnWidth[j], rowHeight, cell, "1", 0, "", true, 0, "")
			}
			pdf.Ln(-1)
		}
	}

	return pdf.Output(w)
}

// line is one row of a PDF page: a competitor, or (row == nil) the row
// with the first letter of the names below it.
type line struct {
	letter string
	row    []string
}

// pageLines splits the competitors into pages of at most perPage lines.
// A letter line comes before the first name of every letter and again at
// the top of a page when the names of that letter go on from the page
// before; a letter line is never left alone at the bottom of a page.
func pageLines(rows [][]string, perPage int) [][]line {
	pages := [][]line{nil}
	prevLetter := ""
	for _, row := range rows {
		letter := firstLetter(row[nameCol])
		showLetter := letter != prevLetter
		need := 1
		if showLetter {
			need++
		}
		if cur := pages[len(pages)-1]; len(cur) > 0 && len(cur)+need > perPage {
			pages = append(pages, nil)
			showLetter = true
		}
		last := len(pages) - 1
		if showLetter {
			pages[last] = append(pages[last], line{letter: letter})
			prevLetter = letter
		}
		pages[last] = append(pages[last], line{letter: letter, row: row})
	}
	return pages
}
