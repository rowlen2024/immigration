package policyfetch

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// 仅提取工作表中保存的值，保留工作表、行号与列号。禁止计算公式、解压到磁盘或跟随外部关系。
const maxBookBytes = 12 << 20

type bookFiles map[string]*zip.File

func (b bookFiles) decode(name string, out any) error {
	f := b[name]
	if f == nil {
		return badFormat
	}
	r, err := f.Open()
	if err != nil {
		return badFormat
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
	if err != nil || uint64(len(data)) != f.UncompressedSize64 || xml.Unmarshal(data, out) != nil {
		return badFormat
	}
	return nil
}

type sheetString struct {
	Text string   `xml:"t"`
	Runs []string `xml:"r>t"`
}

func (s sheetString) value() string {
	return strings.Join(strings.Fields(s.Text+strings.Join(s.Runs, "")), " ")
}

type bookSheet struct {
	Name  string `xml:"name,attr"`
	ID    string `xml:"id,attr"`
	State string `xml:"state,attr"`
}

type sheetCell struct {
	Address string      `xml:"r,attr"`
	Kind    string      `xml:"t,attr"`
	Value   string      `xml:"v"`
	Inline  sheetString `xml:"is"`
}

var cellAddress = regexp.MustCompile("^([A-Z]{1,3})([1-9][0-9]{0,6})$")

func workbookText(ctx context.Context, data []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 256 {
		return "", badFormat
	}
	files := bookFiles{}
	left := uint64(maxBookBytes)
	for _, f := range z.File {
		if f.UncompressedSize64 > left {
			return "", tooLarge
		}
		left -= f.UncompressedSize64
		if files[f.Name] != nil || strings.Contains(f.Name, "\\") || strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "../") {
			return "", badFormat
		}
		files[f.Name] = f
	}
	var workbook struct {
		Sheets []bookSheet `xml:"sheets>sheet"`
	}
	var rels struct {
		All []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if files.decode("xl/workbook.xml", &workbook) != nil || files.decode("xl/_rels/workbook.xml.rels", &rels) != nil {
		return "", badFormat
	}
	targets := map[string]string{}
	for _, rel := range rels.All {
		if rel.Mode != "" && rel.Mode != "Internal" {
			continue
		}
		target := strings.TrimPrefix(rel.Target, "/xl/")
		if strings.HasPrefix(target, "worksheets/") && path.Clean(target) == target && strings.HasSuffix(target, ".xml") {
			if targets[rel.ID] != "" {
				return "", badFormat
			}
			targets[rel.ID] = "xl/" + target
		}
	}
	var shared struct {
		Strings []sheetString `xml:"si"`
	}
	if files["xl/sharedStrings.xml"] != nil && files.decode("xl/sharedStrings.xml", &shared) != nil {
		return "", badFormat
	}
	values := make([]string, len(shared.Strings))
	for i, s := range shared.Strings {
		values[i] = s.value()
	}
	var out strings.Builder
	seen := map[string]bool{}
	for _, sheet := range workbook.Sheets {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if sheet.State != "" && sheet.State != "visible" {
			continue
		}
		name := targets[sheet.ID]
		if name == "" || sheet.Name == "" || seen[name] {
			return "", badFormat
		}
		seen[name] = true
		if err := files.writeSheet(ctx, &out, name, sheet.Name, values); err != nil {
			return "", err
		}
	}
	if out.Len() == 0 {
		return "", empty
	}
	return out.String(), nil
}

func (b bookFiles) writeSheet(ctx context.Context, out *strings.Builder, name, title string, values []string) error {
	var table struct {
		Rows []struct {
			Number int         `xml:"r,attr"`
			Hidden bool        `xml:"hidden,attr"`
			Cells  []sheetCell `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := b.decode(name, &table); err != nil {
		return err
	}
	start := out.Len()
	for _, row := range table.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if row.Hidden {
			continue
		}
		first := true
		for _, cell := range row.Cells {
			value := strings.TrimSpace(cell.Value)
			switch cell.Kind {
			case "s":
				i, err := strconv.Atoi(value)
				if err != nil || i < 0 || i >= len(values) {
					return badFormat
				}
				value = values[i]
			case "inlineStr":
				value = cell.Inline.value()
			case "", "n", "b", "d", "str":
				value = strings.Join(strings.Fields(value), " ")
			default:
				continue
			}
			if value == "" {
				continue
			}
			addr := cellAddress.FindStringSubmatch(cell.Address)
			if addr == nil || addr[2] != strconv.Itoa(row.Number) {
				return badFormat
			}
			if out.Len() == start {
				fmt.Fprintf(out, "工作表 %s\n", title)
			}
			if first {
				fmt.Fprintf(out, "行%d", row.Number)
				first = false
			}
			fmt.Fprintf(out, "\t%s=%s", addr[1], value)
			if out.Len() > TextBytes {
				return tooLarge
			}
		}
		if !first {
			out.WriteByte('\n')
		}
	}
	return nil
}
