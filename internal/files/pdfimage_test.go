// SPDX-License-Identifier: MIT

package files

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/files/pdftest"
)

// TestPDFPageImage: the picture of a scanned page comes as a smaller JPEG; a page of text is no scan; a page beyond the
// end, a broken file and a picture that cannot be told apart from another are refused, never answered with the wrong
// page.
func TestPDFPageImage(t *testing.T) {
	first, second := pdftest.ScanJPEG(2480, 3508, 100), pdftest.ScanJPEG(400, 600, 300)
	file := pdftest.Build([]pdftest.Page{{JPEG: first, W: 2480, H: 3508}, {Text: "Hello"}, {JPEG: second, W: 400, H: 600}})
	got, err := PDFPageImage(bytes.NewReader(file), int64(len(file)), 1)
	if err != nil {
		t.Fatal(err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(got))
	if err != nil || config.Height != ScanImageEdge || config.Width != 2480*ScanImageEdge/3508 {
		t.Errorf("page 1: %+v %v", config, err)
	}
	got, err = PDFPageImage(bytes.NewReader(file), int64(len(file)), 3)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(got))
	if err != nil || img.Bounds().Dx() != 400 {
		t.Fatalf("page 3: %v %v", img.Bounds(), err)
	}
	// The bar of page 3 is at 300, not at 100 as on page 1: the picture is the page's own.
	if dark, light := gray(img, 200, 310), gray(img, 200, 110); dark > 60 || light < 200 {
		t.Errorf("page 3 shows another page's picture: at 310 %d, at 110 %d", dark, light)
	}
	for name, page := range map[string]int{"text": 2, "beyond the end": 4, "zero": 0} {
		if _, err := PDFPageImage(bytes.NewReader(file), int64(len(file)), page); !errors.Is(err, ErrNoScan) {
			t.Errorf("%s: %v", name, err)
		}
	}
	broken := file[:len(file)/2]
	if _, err := PDFPageImage(bytes.NewReader(broken), int64(len(broken)), 1); !errors.Is(err, ErrNoScan) {
		t.Errorf("a broken PDF: %v", err)
	}
	// Two pictures alike in size and length but not in content: which one belongs to the page cannot be told.
	a := pdftest.ScanJPEG(400, 600, 300)
	b := bytes.Clone(a)
	b[len(b)/2] ^= 0x01
	twins := pdftest.Build([]pdftest.Page{{JPEG: a, W: 400, H: 600}, {JPEG: b, W: 400, H: 600}})
	if _, err := PDFPageImage(bytes.NewReader(twins), int64(len(twins)), 2); !errors.Is(err, ErrNoScan) {
		t.Errorf("two pictures alike: %v", err)
	}
	// Alike in height and length, but not in width: the width tells them apart.
	widths := pdftest.Build([]pdftest.Page{{JPEG: a, W: 400, H: 600}, {JPEG: b, W: 401, H: 600}})
	if _, err := PDFPageImage(bytes.NewReader(widths), int64(len(widths)), 2); errors.Is(err, ErrNoScan) {
		t.Errorf("two pictures of other widths: %v", err)
	}
	// A PDF too large is refused before a byte of it is read.
	if _, err := PDFPageImage(readerAt(func([]byte, int64) (int, error) { t.Error("a PDF too large is read"); return 0, nil }), MaxScanPDF+1, 1); !errors.Is(err, ErrNoScan) {
		t.Errorf("a PDF too large: %v", err)
	}
}

func gray(img image.Image, x, y int) uint8 {
	return color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y
}

type readerAt func(p []byte, off int64) (int, error)

func (r readerAt) ReadAt(p []byte, off int64) (int, error) { return r(p, off) }
