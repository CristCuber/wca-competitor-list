package generater

import (
	"archive/zip"
	"io"
	"time"
)

// ZipName is the name of the zip file that holds all check-in PDFs.
func (r *Result) ZipName() string {
	return r.CompetitionID + "-check-in.zip"
}

// WriteZip writes all check-in PDFs of a competition into one zip file.
func WriteZip(w io.Writer, files []File) error {
	zw := zip.NewWriter(w)
	for _, f := range files {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return err
		}
		if err := WritePDF(fw, f); err != nil {
			return err
		}
	}
	return zw.Close()
}
