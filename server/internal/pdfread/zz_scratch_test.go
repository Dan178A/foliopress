package pdfread

import "os"
import "testing"

func TestScratchDump(t *testing.T) {
	path := os.Getenv("SCRATCH_PDF")
	if path == "" {
		t.Skip("SCRATCH_PDF no definido")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("version=%s pages=%d info=%v", pdf.Version(), pdf.PageCount(), pdf.Info())
	for i := 0; i < pdf.PageCount(); i++ {
		w, h, err := pdf.PageSizePt(i)
		if err != nil {
			t.Fatal(err)
		}
		txt, err := pdf.PageText(i)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("--- page %d (%.2f x %.2f pt = %.2f x %.2f mm)\n%s", i+1, w, h, w*25.4/72, h*25.4/72, txt)
	}
}
