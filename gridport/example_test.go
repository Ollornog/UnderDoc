// SPDX-License-Identifier: MIT

package gridport_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Ollornog/gridport"
)

// The example of README.md, on the workbook LibreOffice made.
func ExampleRead() {
	f, err := os.Open("testdata/libreoffice/budget.xlsx")
	if err != nil {
		panic(err)
	}
	defer func() { _ = f.Close() }()
	info, _ := f.Stat()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	wb, err := gridport.Read(ctx, f, info.Size(), gridport.TypeXLSX, "budget.xlsx")
	var limit *gridport.LimitError
	switch {
	case errors.As(err, &limit), errors.Is(err, gridport.ErrBomb):
		fmt.Println("too large:", err)
		return
	case err != nil:
		fmt.Println("unreadable:", err)
		return
	}
	fmt.Println(wb.Visible())
	s, visible := wb.Sheet("Budget")
	if visible {
		grid := wb.Grid(s, gridport.Rect{R1: 1, C1: 1, R2: 2, C2: 2}, gridport.German, 0, 500)
		fmt.Println(grid.Rows[1].Cells[0].Text, grid.Rows[1].Cells[1].Text)
		_ = gridport.WriteCSV(os.Stdout, wb, s, gridport.Rect{R1: 1, C1: 1, R2: 2, C2: 2})
	}
	// Output:
	// [Budget Odd <&> it's]
	// Rent 1.234,50 €
	// "Item","Amount"
	// "Rent","1234.5"
}
