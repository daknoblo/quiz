// Package pdftest reads back the text of documents written by package pdf, so tests can
// check what a reader of the file would see. It understands only that package's output.
package pdftest

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var (
	objectStart = regexp.MustCompile(`(?m)^(\d+) 0 obj\n`)
	lengthRe    = regexp.MustCompile(`/Length (\d+)`)
	refRe       = regexp.MustCompile(`/(\w+) (\d+) 0 R`)
	bfchar      = regexp.MustCompile(`<([0-9A-F]{4})> <([0-9A-F]+)>`)
	showRe      = regexp.MustCompile(`/F(\d+) [\d.]+ Tf [^T]*?Td <([0-9A-F]*)> Tj`)
)

type object struct {
	dict   string
	stream []byte
}

func parse(data []byte) (map[int]object, error) {
	objects := map[int]object{}
	starts := objectStart.FindAllSubmatchIndex(data, -1)
	for _, loc := range starts {
		n, _ := strconv.Atoi(string(data[loc[2]:loc[3]]))
		rest := data[loc[1]:]
		head := rest[:min(len(rest), 4096)]
		if i := bytes.Index(head, []byte("\nstream\n")); i >= 0 {
			dict := string(rest[:i])
			m := lengthRe.FindStringSubmatch(dict)
			if m == nil {
				return nil, fmt.Errorf("object %d: no length", n)
			}
			size, _ := strconv.Atoi(m[1])
			body := rest[i+len("\nstream\n"):]
			if size > len(body) {
				return nil, fmt.Errorf("object %d: truncated stream", n)
			}
			body = body[:size]
			if strings.Contains(dict, "/FlateDecode") {
				r, err := zlib.NewReader(bytes.NewReader(body))
				if err != nil {
					return nil, fmt.Errorf("object %d: %w", n, err)
				}
				if body, err = io.ReadAll(r); err != nil {
					return nil, fmt.Errorf("object %d: %w", n, err)
				}
			}
			objects[n] = object{dict: dict, stream: body}
			continue
		}
		end := bytes.Index(rest, []byte("\nendobj"))
		if end < 0 {
			return nil, fmt.Errorf("object %d: no end", n)
		}
		objects[n] = object{dict: string(rest[:end])}
	}
	return objects, nil
}

// Pages returns the text of every page, one drawn string per line in drawing order.
func Pages(data []byte) ([]string, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
		return nil, fmt.Errorf("not a PDF")
	}
	objects, err := parse(data)
	if err != nil {
		return nil, err
	}
	// Glyph index to character for each font resource name.
	maps := map[string]map[string]string{}
	for n, o := range objects {
		if !strings.Contains(o.dict, "/Subtype /Type0") {
			continue
		}
		m := refRe.FindAllStringSubmatch(o.dict, -1)
		for _, ref := range m {
			if ref[1] != "ToUnicode" {
				continue
			}
			uni, _ := strconv.Atoi(ref[2])
			glyphs := map[string]string{}
			for _, e := range bfchar.FindAllStringSubmatch(string(objects[uni].stream), -1) {
				raw, _ := hex.DecodeString(e[2])
				var sb strings.Builder
				for i := 0; i+1 < len(raw); i += 2 {
					sb.WriteRune(rune(uint16(raw[i])<<8 | uint16(raw[i+1])))
				}
				glyphs[e[1]] = sb.String()
			}
			maps[fmt.Sprint(n)] = glyphs
		}
	}
	var pages []string
	for n := 1; n <= len(objects)+1; n++ {
		o, ok := objects[n]
		if !ok || !strings.Contains(o.dict, "/Type /Page ") {
			continue
		}
		fonts := map[string]map[string]string{}
		for _, ref := range refRe.FindAllStringSubmatch(o.dict, -1) {
			if strings.HasPrefix(ref[1], "F") {
				fonts[ref[1][1:]] = maps[ref[2]]
			}
		}
		content := ""
		for _, ref := range refRe.FindAllStringSubmatch(o.dict, -1) {
			if ref[1] == "Contents" {
				id, _ := strconv.Atoi(ref[2])
				content = string(objects[id].stream)
			}
		}
		var lines []string
		for _, m := range showRe.FindAllStringSubmatch(content, -1) {
			glyphs := fonts[m[1]]
			var sb strings.Builder
			for i := 0; i+4 <= len(m[2]); i += 4 {
				sb.WriteString(glyphs[m[2][i:i+4]])
			}
			lines = append(lines, sb.String())
		}
		pages = append(pages, strings.Join(lines, "\n"))
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages")
	}
	return pages, nil
}

// Images returns the embedded JPEG pictures in document order.
func Images(data []byte) ([][]byte, error) {
	objects, err := parse(data)
	if err != nil {
		return nil, err
	}
	var images [][]byte
	for n := 1; n <= len(objects)+1; n++ {
		if o, ok := objects[n]; ok && strings.Contains(o.dict, "/Subtype /Image") && strings.Contains(o.dict, "/DCTDecode") {
			images = append(images, o.stream)
		}
	}
	return images, nil
}
