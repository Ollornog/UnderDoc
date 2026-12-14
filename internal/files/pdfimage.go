// SPDX-License-Identifier: MIT

package files

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"

	"github.com/ledongthuc/pdf"
)

// The picture of a page of a scanned PDF (T-37, ADR-34): a scanner writes each page as one JPEG image, which a reader of
// the text finds nothing in. An agent reads such a page as that image, made smaller, never as the bytes of the file. Go
// alone does it, without a renderer: the page names its image, and the image's own bytes are the JPEG. A page drawn
// from text and lines has no such image and is read as text.

// MaxScanPDF is the largest PDF whose page images are read: the file is read whole into memory.
const MaxScanPDF = 64 << 20

// ScanImageEdge is the longer edge of the picture of a page an agent gets: enough to read a typed page.
const ScanImageEdge = 1600

// ErrNoScan is a page that is not a scan: no JPEG image on it, or one that cannot be told apart from others.
var ErrNoScan = errors.New("this page is no scan: it has no picture of its own; read its text")

// scanImage is the JPEG image a page shows, as its dictionary names it.
type scanImage struct {
	width, height, length int64
}

// streamDict finds, before the keyword stream, the dictionary of the stream: from the last "obj" to "stream".
var streamKeyword = regexp.MustCompile(`stream\r?\n`)

// PDFPageImage returns the picture of a page (from 1) of a scanned PDF as a JPEG whose longer edge is at most
// ScanImageEdge. The reader of PDF panics on some broken files, which here is only a failure.
func PDFPageImage(r io.ReaderAt, size int64, page int) (out []byte, err error) {
	defer func() {
		if p := recover(); p != nil {
			out, err = nil, fmt.Errorf("%w: a broken PDF (%v)", ErrNoScan, p)
		}
	}()
	if size > MaxScanPDF {
		return nil, fmt.Errorf("%w: the PDF is larger than %d MB", ErrNoScan, MaxScanPDF>>20)
	}
	data := make([]byte, size)
	if _, err := r.ReadAt(data, 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	doc, err := pdf.NewReader(bytes.NewReader(data), size)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoScan, err)
	}
	if page < 1 || page > doc.NumPage() {
		return nil, fmt.Errorf("%w: the PDF has %d pages", ErrNoScan, doc.NumPage())
	}
	p := doc.Page(page)
	if p.V.IsNull() {
		return nil, ErrNoScan
	}
	var best scanImage
	xobjects := p.Resources().Key("XObject")
	for _, name := range xobjects.Keys() {
		x := xobjects.Key(name)
		if x.Key("Subtype").Name() != "Image" || !onlyDCT(x.Key("Filter")) {
			continue
		}
		img := scanImage{width: x.Key("Width").Int64(), height: x.Key("Height").Int64(), length: x.Key("Length").Int64()}
		if img.width*img.height > best.width*best.height {
			best = img
		}
	}
	if best.length <= 0 || best.width < 200 || best.height < 200 {
		return nil, ErrNoScan
	}
	jpg, err := findJPEG(data, best)
	if err != nil {
		return nil, err
	}
	return Thumbnail(bytes.NewReader(jpg), ScanImageEdge)
}

// onlyDCT tells whether a stream is filtered by DCTDecode alone: its bytes are a JPEG as they stand.
func onlyDCT(filter pdf.Value) bool {
	switch filter.Kind() {
	case pdf.Name:
		return filter.Name() == "DCTDecode"
	case pdf.Array:
		return filter.Len() == 1 && filter.Index(0).Name() == "DCTDecode"
	}
	return false
}

// findJPEG finds the bytes of the image in the file: the one stream whose dictionary names DCTDecode and the image's
// width and height, with as many bytes as it is long, starting as a JPEG starts and followed by endstream. More than one
// such stream with other bytes cannot be told apart, so none is taken.
func findJPEG(data []byte, img scanImage) ([]byte, error) {
	width := regexp.MustCompile(`/Width\s+` + strconv.FormatInt(img.width, 10) + `\b`)
	height := regexp.MustCompile(`/Height\s+` + strconv.FormatInt(img.height, 10) + `\b`)
	var found []byte
	for _, at := range streamKeyword.FindAllIndex(data, -1) {
		start, end := at[1], at[1]+int(img.length)
		if end > len(data) || !bytes.HasPrefix(data[start:], []byte{0xFF, 0xD8, 0xFF}) {
			continue
		}
		rest := bytes.TrimLeft(data[end:min(end+16, len(data))], "\r\n ")
		if !bytes.HasPrefix(rest, []byte("endstream")) {
			continue
		}
		head := data[max(0, at[0]-4096):at[0]]
		if obj := bytes.LastIndex(head, []byte(" obj")); obj >= 0 {
			head = head[obj:]
		}
		if !bytes.Contains(head, []byte("/DCTDecode")) || !width.Match(head) || !height.Match(head) {
			continue
		}
		jpg := data[start:end]
		if found != nil && !bytes.Equal(found, jpg) {
			return nil, fmt.Errorf("%w: its picture cannot be told apart from another", ErrNoScan)
		}
		found = jpg
	}
	if found == nil {
		return nil, ErrNoScan
	}
	return found, nil
}
