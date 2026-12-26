package documenttext

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"strings"

	"golang.org/x/net/html"
)

func extractEPUB(file *os.File) (string, error) {
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	book, err := zip.NewReader(file, info.Size())
	if err != nil {
		return "", err
	}
	left := int64(maxSourceBytes)
	readEntry := func(name string) ([]byte, error) {
		entry, err := book.Open(name)
		if err != nil {
			return nil, err
		}
		defer entry.Close()
		data, err := io.ReadAll(io.LimitReader(entry, left+1))
		left -= int64(len(data))
		if left < 0 {
			return nil, errTooLarge
		}
		return data, err
	}

	var container struct {
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	data, err := readEntry("META-INF/container.xml")
	if err != nil {
		return "", err
	}
	if err := xml.Unmarshal(data, &container); err != nil {
		return "", err
	}
	if len(container.Rootfiles) == 0 {
		return "", errors.New("в EPUB нет описания книги")
	}
	opf := container.Rootfiles[0].Path
	data, err = readEntry(opf)
	if err != nil {
		return "", err
	}

	var pkg struct {
		Manifest []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
			Type string `xml:"media-type,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			ID string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := xml.Unmarshal(data, &pkg); err != nil {
		return "", err
	}
	chapters := make(map[string]string)
	for _, item := range pkg.Manifest {
		if item.Type == "application/xhtml+xml" || item.Type == "text/html" {
			chapters[item.ID] = item.Href
		}
	}
	var text strings.Builder
	seen := make(map[string]bool)
	for i, item := range pkg.Spine {
		if i > 0 {
			text.WriteByte('\f')
		}
		href, ok := chapters[item.ID]
		if !ok {
			continue
		}
		ref, err := url.Parse(href)
		if err != nil || ref.IsAbs() || ref.Host != "" || strings.HasPrefix(ref.Path, "/") {
			return "", fmt.Errorf("некорректная ссылка в EPUB: %q", href)
		}
		name := path.Join(path.Dir(opf), ref.Path)
		if seen[name] {
			continue
		}
		seen[name] = true
		data, err := readEntry(name)
		if err != nil {
			return "", err
		}
		if err := appendChapterText(&text, data); err != nil {
			return "", err
		}
	}
	return text.String(), nil
}

func appendChapterText(text *strings.Builder, data []byte) error {
	tokens := html.NewTokenizer(bytes.NewReader(data))
	tokens.SetMaxBuf(1 << 20)
	ignored := ""
	for {
		switch tokenType := tokens.Next(); tokenType {
		case html.ErrorToken:
			if err := tokens.Err(); err != io.EOF {
				return err
			}
			return nil
		case html.TextToken:
			if ignored == "" {
				text.Write(bytes.ReplaceAll(tokens.Text(), []byte{'\f'}, []byte{' '}))
			}
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			tag, _ := tokens.TagName()
			name := string(tag)
			if ignored != "" {
				if tokenType == html.EndTagToken && name == ignored {
					ignored = ""
				}
				continue
			}
			switch name {
			case "head", "script", "style":
				if tokenType == html.StartTagToken {
					ignored = name
				}
			case "p", "div", "br", "li", "tr", "td", "section", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6":
				text.WriteByte(' ')
			}
		}
	}
}
