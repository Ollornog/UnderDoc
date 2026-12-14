// SPDX-License-Identifier: MIT

// Package pdftest writes small PDFs for tests: pages scanned as a JPEG picture, as a scanner stores them, or of text.
package pdftest

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
)

// ScanJPEG is a page as a scanner sees it: white with a dark bar of 20 pixels at row bar, so two pages differ.
func ScanJPEG(w, h, bar int) []byte {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetGray(x, y, color.Gray{Y: 255})
			if y >= bar && y < bar+20 {
				img.SetGray(x, y, color.Gray{Y: 10})
			}
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Page is a page of a test PDF: a picture as a scanner writes it (JPEG with its width and height), or Text.
type Page struct {
	JPEG []byte
	W, H int
	Text string
}

// Build writes a PDF with an xref table, so a reader finds every object.
func Build(pages []Page) []byte {
	var b bytes.Buffer
	var offsets []int
	obj := func(body string, stream []byte) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s", len(offsets), body)
		if stream != nil {
			b.WriteString("\nstream\n")
			b.Write(stream)
			b.WriteString("\nendstream")
		}
		b.WriteString("\nendobj\n")
	}
	b.WriteString("%PDF-1.4\n")
	kids := ""
	for i := range pages {
		kids += fmt.Sprintf("%d 0 R ", 3+3*i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>", nil)
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(pages)), nil)
	for i, p := range pages {
		content, x := 4+3*i, 5+3*i
		if p.JPEG != nil {
			obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>", x, content), nil)
			draw := []byte("q 595 0 0 842 0 0 cm /Im0 Do Q")
			obj(fmt.Sprintf("<< /Length %d >>", len(draw)), draw)
			obj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>",
				p.W, p.H, len(p.JPEG)), p.JPEG)
			continue
		}
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", x, content), nil)
		draw := []byte("BT /F1 12 Tf 72 720 Td (" + p.Text + ") Tj ET")
		obj(fmt.Sprintf("<< /Length %d >>", len(draw)), draw)
		obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", nil)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}
