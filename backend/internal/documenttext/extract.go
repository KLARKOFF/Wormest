// Package documenttext извлекает текст из файлов библиотеки для поиска.
package documenttext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxSourceBytes  = 16 << 20
	maxIndexedRunes = 1_000_000
)

var errTooLarge = errors.New("слишком много текста или разметки")

func Extract(ctx context.Context, dir, filename, kind string) (string, error) {
	file, err := os.OpenInRoot(dir, filename)
	if err != nil {
		return "", err
	}
	defer file.Close()

	var text string
	switch kind {
	case "pdf":
		text, err = extractPDF(ctx, file)
	case "epub":
		text, err = extractEPUB(file)
	default:
		return "", fmt.Errorf("неподдерживаемый тип документа: %s", kind)
	}
	if err != nil {
		return "", err
	}
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "\uFFFD")
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > maxIndexedRunes {
		text = string([]rune(text)[:maxIndexedRunes])
	}
	return text, nil
}

func extractPDF(ctx context.Context, file *os.File) (string, error) {
	cmd := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = file
	cmd.WaitDelay = 2 * time.Second
	var output limitedPDFText
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext: %w", err)
	}
	return output.text.String(), nil
}

type limitedPDFText struct{ text bytes.Buffer }

func (b *limitedPDFText) Write(p []byte) (int, error) {
	if len(p) > maxSourceBytes-b.text.Len() {
		return 0, errTooLarge
	}
	return b.text.Write(p)
}
