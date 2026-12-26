package documenttext

import (
	"archive/zip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExtractEPUBUsesSpineOrderAndVisibleText(t *testing.T) {
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "book.epub"))
	if err != nil {
		t.Fatal(err)
	}
	book := zip.NewWriter(file)
	entries := map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="Book/package.opf"/></rootfiles></container>`,
		"Book/package.opf": `<package><manifest>
			<item id="first" href="chapter%201.xhtml" media-type="application/xhtml+xml"/>
			<item id="second" href="chapter2.xhtml" media-type="application/xhtml+xml"/>
			<item id="other" href="other.xhtml" media-type="application/xhtml+xml"/>
			</manifest><spine><itemref idref="second"/><itemref idref="first"/></spine></package>`,
		"Book/chapter 1.xhtml": `<html><head><title>не текст главы</title></head><body><p>Глава &amp; пример</p></body></html>`,
		"Book/chapter2.xhtml":  `<html><body><script>скрипт</script><p>Чи<em>таем</em></p><p>книгу</p></body></html>`,
		"Book/other.xhtml":     `<html><body>не входит в порядок чтения</body></html>`,
	}
	for name, content := range entries {
		entry, err := book.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := Extract(t.Context(), dir, "book.epub", "epub")
	if err != nil || got.Text != "Читаем книгу Глава & пример" || !slices.Equal(got.Starts, []int32{0, 13}) {
		t.Fatalf("Extract = %+v, %v", got, err)
	}
}

func TestExtractPDF(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is unavailable")
	}
	dir := t.TempDir()
	content := "BT /F1 14 Tf 50 100 Td (Searchable PDF text) Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var pdf strings.Builder
	pdf.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, object := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	if err := os.WriteFile(filepath.Join(dir, "scan.pdf"), []byte(pdf.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := Extract(t.Context(), dir, "scan.pdf", "pdf")
	if err != nil || got.Text != "Searchable PDF text" {
		t.Fatalf("Extract = %+v, %v", got, err)
	}
}

func TestBlankPagesAndUnicode(t *testing.T) {
	got := normalize("\f Привет \n 🌍\f\f вторая часть")
	if got.Text != "Привет 🌍 вторая часть" || !slices.Equal(got.Starts, []int32{0, 0, 8, 9}) {
		t.Fatalf("normalize = %+v", got)
	}
}
