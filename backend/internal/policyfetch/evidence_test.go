package policyfetch

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

const checklist = "https://www.gov.hk/tc/nonresidents/visarequire/visasentrypermits/applyqmas.htm"
const workbookURL = "https://www.uscis.gov/sites/default/files/document/data/i140_fy2026_q4_v1.xlsx"

type evidenceTransport func(*http.Request) (*http.Response, error)

func (f evidenceTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEvidenceTransport(t *testing.T) {
	for _, u := range []string{"", checklist + "?target=data", checklist + "#a", strings.Replace(checklist, "gov.hk/", "gov.hk.example/", 1), strings.Replace(checklist, "/tc/", "/tc/../tc/", 1), "https://127.0.0.1/a.htm", "https://www.uscis.gov/x.xlsx"} {
		if CanReadEvidence(u) {
			t.Errorf("incorrect authorization %q", u)
		}
	}
	const page = "<html><body><main><table><tr><th>材料</th><th>首次</th><th>非首次</th></tr><tr><td>证明</td><td></td><td><img alt='tick'></td></tr></table><script>not-visible</script></main></body></html>"
	for _, tt := range []struct {
		code int
		kind string
		ok   bool
	}{{200, "text/html", true}, {302, "text/html", false}, {200, "application/zip", false}, {200, "text/html; charset=big5", false}} {
		called := 0
		s, err := readEvidence(t.Context(), checklist, evidenceTransport(func(req *http.Request) (*http.Response, error) {
			called++
			if req.URL.String() != checklist || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
				t.Fatal("unexpected request")
			}
			return &http.Response{StatusCode: tt.code, Header: http.Header{"Content-Type": {tt.kind}, "Location": {workbookURL}}, Body: io.NopCloser(strings.NewReader(page)), ContentLength: int64(len(page))}, nil
		}))
		if called != 1 || (err == nil) != tt.ok || tt.ok && (!strings.Contains(s, "证明\t[空]\t[tick]") || strings.Contains(s, "not-visible")) {
			t.Fatal(tt, s, err)
		}
	}
}

func TestWorkbookCells(t *testing.T) {
	book := func(index string, extra bool) []byte {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		write := func(name, body string) {
			w, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(w, body); err != nil {
				t.Fatal(err)
			}
		}
		write("xl/workbook.xml", `<workbook><sheets><sheet name="A" sheetId="17" r:id="rId8"/></sheets></workbook>`)
		write("xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId8" Target="worksheets/sheet1.xml"/></Relationships>`)
		write("xl/sharedStrings.xml", `<sst><si><r><t>NI</t></r><r><t>W</t></r></si></sst>`)
		write("xl/worksheets/sheet1.xml", `<worksheet><sheetData><row r="8"><c r="A8" t="s"><v>`+index+`</v></c><c r="C8"><f>NOT_READ</f><v>1217</v></c><c r="D8" t="inlineStr"><is><t>note</t></is></c></row></sheetData></worksheet>`)
		if extra {
			write("large", strings.Repeat("x", maxBookBytes))
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	s, err := workbookText(t.Context(), book("0", false))
	if err != nil || s != "工作表 A\n行8\tA=NIW\tC=1217\tD=note\n" {
		t.Fatal(s, err)
	}
	for _, bad := range [][]byte{book("2", false), book("0", true), []byte("not zip")} {
		if _, err := workbookText(t.Context(), bad); err == nil {
			t.Fatal("unsafe workbook")
		}
	}
}

func TestPublicEvidenceLive(t *testing.T) {
	if os.Getenv("CHECK_PUBLIC_EVIDENCE") != "1" {
		t.Skip("opt-in public website smoke check")
	}
	for _, tt := range []struct {
		url   string
		parts []string
	}{
		{checklist, []string{"申請人的近照", "最多可上載", "旅行證件", "5Mbytes"}},
		{"https://www.gov.hk/sc/residents/immigration/nonpermanent/applyextensionstay/TTPSentrants.htm", []string{"2026年1月30日", "问卷"}},
		{workbookURL, []string{"RADP Summary", "O=1217", "P=3183", "O=3714", "P=4727"}},
	} {
		t.Run(tt.parts[0], func(t *testing.T) {
			t.Parallel()
			s, err := ReadEvidence(t.Context(), tt.url)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range tt.parts {
				if !strings.Contains(s, p) {
					t.Errorf("missing %s", p)
				}
			}
		})
	}
}
