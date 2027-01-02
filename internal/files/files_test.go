package files

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/patients"
)

// asXML writes a FHIR JSON record as FHIR XML, without help from the code under test.
func asXML(b *strings.Builder, r map[string]any) {
	fmt.Fprintf(b, "<%s xmlns=%q>", r["resourceType"], fhirSpace)
	fieldsXML(b, r, false)
	fmt.Fprintf(b, "</%s>", r["resourceType"])
}

func fieldsXML(b *strings.Builder, o map[string]any, inside bool) {
	names := map[string]bool{}
	for k := range o {
		names[strings.TrimPrefix(k, "_")] = true
	}
	for name := range names {
		if name == "resourceType" || inside && (name == "id" || name == "url" && isExtension(o)) {
			continue // the element's name, or an attribute already written
		}
		all, more := list(o[name]), list(o["_"+name])
		for i := range max(len(all), len(more)) {
			var v any
			var extra map[string]any
			if i < len(all) {
				v = all[i]
			}
			if i < len(more) {
				extra, _ = more[i].(map[string]any)
			}
			switch x := v.(type) {
			case map[string]any:
				if x["resourceType"] != nil {
					fmt.Fprintf(b, "<%s>", name)
					asXML(b, x)
				} else {
					start(b, name, x, nil)
					fieldsXML(b, x, true)
				}
				fmt.Fprintf(b, "</%s>\n", name)
			default:
				if name == "div" {
					b.WriteString(v.(string))
					continue
				}
				start(b, name, extra, v)
				fieldsXML(b, extra, true)
				fmt.Fprintf(b, "</%s>\n", name)
			}
		}
	}
}

func isExtension(o map[string]any) bool {
	if o["extension"] != nil {
		return true
	}
	for k := range o {
		if strings.HasPrefix(k, "value") || strings.HasPrefix(k, "_value") {
			return true
		}
	}
	return false
}

func start(b *strings.Builder, name string, o map[string]any, v any) {
	fmt.Fprintf(b, "<%s", name)
	if id, ok := o["id"].(string); ok {
		fmt.Fprintf(b, ` id="%s"`, html.EscapeString(id))
	}
	if u, ok := o["url"].(string); ok && isExtension(o) {
		fmt.Fprintf(b, ` url="%s"`, html.EscapeString(u))
	}
	if v != nil {
		fmt.Fprintf(b, ` value="%s"`, html.EscapeString(fmt.Sprint(v)))
	}
	b.WriteString(">")
}

func list(v any) []any {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		return v
	}
	return []any{v}
}

func parse(t *testing.T, raw []byte) (v map[string]any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestXMLSaysTheSameAsJSON(t *testing.T) {
	all := map[string][]byte{"parts": []byte(`{"resourceType":"Patient","id":"a","active":false,"birthDate":"2026-02-01","_birthDate":{"id":"b","extension":[{"url":"http://a.example","valueDateTime":"2026-02-01T10:00:00Z"}]},
		"contained":[{"resourceType":"Organization","id":"o","name":"A & B <x> \"y\""}],"name":[{"given":["Ada","Obi",null],"_given":[null,null,{"extension":[{"url":"http://a.example","valueCode":"unknown"}]}]}],
		"text":{"status":"generated","div":"<div xmlns=\"http://www.w3.org/1999/xhtml\">Hi <b>you</b> &amp; me<br/></div>"},"multipleBirthInteger":2}`)}
	for _, s := range patients.Situations() {
		all[s.Code] = s.Text()
	}
	cases, err := filepath.Glob("../../docs/research/reality-check/cases/*.json")
	if err != nil || len(cases) < 15 {
		t.Fatal(err, len(cases))
	}
	for _, c := range cases {
		if raw, err := os.ReadFile(c); err != nil {
			t.Fatal(err)
		} else if filepath.Base(c) != "cases.json" {
			all[c] = raw
		}
	}
	for name, raw := range all {
		want := parse(t, raw)
		var b strings.Builder
		asXML(&b, want)
		f, err := Read("", []byte(b.String()))
		if err != nil {
			t.Error(name, err)
			continue
		}
		if got := parse(t, f.Docs[0].Raw); !reflect.DeepEqual(got, want) {
			t.Errorf("%s changed:\n%s\n%s", name, f.Docs[0].Raw, raw)
		}
	}
}

func TestMistakesInXMLReachTheCheck(t *testing.T) {
	for in, want := range map[string]string{
		`<gender value="a"/><gender value="b"/>`: `"gender": [`,
		`<colour value="red"/>`:                  `"colour": "red"`,
		`<active value="yes"/>`:                  `"active": "yes"`,
		`<birthDate/>`:                           `"birthDate": ""`,
	} {
		f, err := Read("", []byte(`<Patient xmlns="http://hl7.org/fhir">`+in+`</Patient>`))
		if err != nil || !strings.Contains(string(f.Docs[0].Raw), want) {
			t.Error(in, err, f)
		}
	}
}

// FHIR XML allows few attributes, and one value for each. Reading more into them would turn a wrong record into a right one.
func TestInvalidXMLIsNotMended(t *testing.T) {
	for _, in := range []string{
		`<gender value="male" value="Zikora"/>`,
		`<gender xmlns:x="urn:x" x:value="Zikora"/>`,
		`<gender><value value="Zikora"/></gender>`,
		`<birthDate><value/></birthDate>`,
		`<gender code="Zikora"/>`,
		`<name use="Zikora"/>`,
		`<name><id value="Zikora"/></name>`,
		`<extension><url value="Zikora"/></extension>`,
		`<contained><Organization id="Zikora"/></contained>`,
	} {
		_, err := Read("", []byte(`<Patient xmlns="http://hl7.org/fhir">`+in+`</Patient>`))
		if err == nil || !strings.Contains(err.Error(), "near line 1") || strings.Contains(err.Error(), "Zikora") {
			t.Error(in, err)
		}
	}
	if _, err := Read("", []byte(`<Patient xmlns="http://hl7.org/fhir" gender="male"/>`)); err == nil {
		t.Error("a field written as an attribute was read")
	}
}

func TestLinesInXML(t *testing.T) {
	f, err := Read("", []byte("<Patient xmlns=\"http://hl7.org/fhir\">\n<name>\n<family value=\"x\"/>\n</name>\n<name><given value=\"a\"/>\n<given value=\"b\"/></name>\n</Patient>"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	f.Docs[0].Lines(func(p string, n int) { got[p] = n })
	if want := map[string]int{"": 1, "name[0]": 2, "name[0].family": 3, "name[1]": 5, "name[1].given[0]": 5, "name[1].given[1]": 6}; !reflect.DeepEqual(got, want) {
		t.Error(got)
	}
}

func TestFilesThatAreRefusedSayWhy(t *testing.T) {
	const secret = "Zikora"
	deep := strings.Repeat("<a>", 70) + strings.Repeat("</a>", 70)
	fhir := func(s string) string { return `<Patient xmlns="http://hl7.org/fhir">` + s + `</Patient>` }
	for in, want := range map[string]string{
		"%PDF-1.7 " + secret:                         "a PDF",
		"\x89PNG\r\n" + secret:                       "a picture",
		"\xd0\xcf\x11\xe0" + secret:                  "an older or locked Excel",
		"PK\x03\x04" + secret:                        "not a whole Excel",
		"\x1f\x8b" + secret:                          "compressed",
		"MSH|^~\\&|" + secret:                        "HL7 version 2",
		"@prefix fhir: " + secret:                    "Turtle",
		"\xff\xfeN\x00":                              "UTF-8",
		"name,surname\nZikora\xe9,b":                 "UTF-8",
		"what,ever\n" + secret + ",b":                "no headings",
		"Surname,Sex\n":                              "no rows",
		`<ClinicalDocument xmlns="urn:hl7-org:v3"/>`: "CDA",
		`<project>` + secret + `</project>`:          "not a FHIR record",
		fhir(secret):                                 "text where a value should be",
		fhir(`<name>`) + secret:                      "not valid XML",
		fhir(deep):                                   "nested too deeply",
		fhir(`<x xmlns="urn:Zikora"/>`):              "another standard",
		fhir(`<contained/>`):                         "has none",
		fhir(``) + fhir(``):                          "",
		`<!DOCTYPE p [<!ENTITY e "Zikora">]>` + fhir(`<id value="&e;"/>`): "document type",
		`<?xml version="1.0" encoding="latin1"?>` + fhir(``):              "not valid XML",
	} {
		_, err := Read("", []byte(in))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), secret) {
			t.Errorf("%.40q: %v", in, err)
		}
	}
	for _, in := range []string{"", "  ", `{"a":1}`, "[1]", "hello"} { // left to the JSON reader
		if f, err := Read("", []byte(in)); err != nil || !f.JSON {
			t.Error(in, err)
		}
	}
}

func TestRegister(t *testing.T) {
	raw, err := os.ReadFile("testdata/register.csv")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read("register.csv", raw)
	if err != nil || len(f.Docs) != 3 {
		t.Fatal(err, len(f.Docs))
	}
	for _, want := range []string{"4 rows", "column M.", "day first"} {
		if !strings.Contains(f.Note, want) {
			t.Error(want, "is not in", f.Note)
		}
	}
	first := string(f.Docs[0].Raw)
	for _, want := range []string{`"birthDate": "2026-02-01"`, `"gender": "female"`, `"state": "EN"`, `"district": "en-aninri"`, "IMMZ.Z.DE4", "IMMZ.Z.DE11", `"lotNumber": "INV-2"`} {
		if !strings.Contains(first, want) {
			t.Error(want, "is not in", first)
		}
	}
	if strings.Count(first, `"Patient"`) != 1 {
		t.Error("two doses made two people")
	}
	third := string(f.Docs[2].Raw) // what cannot be read stays as it was, for the check to find
	for _, want := range []string{`"31/02/2026"`, `"gender": "x"`, "la-surulere", "IMMZ.Z.DE1"} {
		if !strings.Contains(third, want) {
			t.Error(want, "is not in", third)
		}
	}
	var lines []int
	f.Docs[0].Lines(func(_ string, n int) { lines = append(lines, n) })
	if !slices.Equal(lines, []int{3, 3, 3, 4}) {
		t.Error(lines)
	}
}

func TestRegisterReadsWhatPeopleWrite(t *testing.T) {
	one := func(head, row string) string {
		t.Helper()
		f, err := Read("", []byte(head+"\n"+row+"\n"))
		if err != nil {
			t.Fatal(head, err)
		}
		return string(f.Docs[0].Raw) + f.Note
	}
	for _, x := range [][4]string{
		{"Name of child;Sex;BCG;OPV 0 date;Penta 1", "Ada Obi;boy;2 Feb 2026;-;no", "IMMZ.Z.DE1\"", "IMMZ.Z.DE3"},
		{"Surname,LGA,Ward", "Obi,Obi,Adudu", `"text": "Obi, Adudu"`, "district"}, // two states have an Obi
		{"Surname,State,LGA", "Obi,FCT,Nowhere", `"district": "Nowhere"`, "column"},
		{"Surname,State,LGA", "Obi,Lagos,Surulere", `"district": "la-surulere"`, "column"},
		// An area in two states keeps the state's own area, and one under another state keeps what was typed.
		{"Surname,State,LGA", "Obi,Kano,Surulere", `"district": "Surulere"`, "column"},
		{"Surname,LGA", "Obi,Surulere", `"text": "Surulere"`, "district"},
		{"Surname\tSex", "Obi\tF", `"gender": "female"`, "column"},
		{"Surname,Sex,Batch", "Obi,F,INV-1", "column C.", "lotNumber"}, // nothing says which dose
		{"Surname,Sex,Surname", "Obi,F,Eze", "column C.", "Eze"},
		{"Surname,Sex", "Obi,F,extra", "column C onwards.", "extra"},
		{"Surname,Vaccine,Dose", "Obi,OPV,2", "IMMZ.Z.DE9", "column"},
		{"Surname,Vaccine", "Obi,OPV", `"text": "OPV"`, "IMMZ"},
		{"Surname,DOB", "Obi,02/13/2026", "02/13/2026", "day first"},
		{"Surname,DOB", "Obi,04/03/2026\nEze,04/23/2026", "check every date", "timezone"},
		{"Surname,DOB", "Obi,2026-02-01 08:30", "Times of day were left out", "08:30"},
		{"Surname,DOB", "Obi,2026-02-01 00:00:00", `"2026-02-01"`, "Times"},
		{"Surname,Vaccine,Batch,Expiry", "Obi,,INV-9,01/01/2020", `"lotNumber": "INV-9"`, "column"},                                       // a dose of nobody knows what
		{"Child name,Date of birth,First vaccine,Second vaccine,Third vaccine", "Ada Obi,2026-02-01,BCG,OPV 0,HepB 0", "Ada Obi", "IMMZ"}, // names of vaccines are not headings here
	} {
		if got := one(x[0], x[1]); !strings.Contains(got, x[2]) || strings.Contains(got, x[3]) {
			t.Errorf("%q gave %s", x[:2], got)
		}
	}
}

func TestRegisterHeadingsWithDetails(t *testing.T) {
	for in, want := range map[string]string{
		"Date of Birth (DD/MM/YYYY)": "born",
		"Sex (M/F)":                  "sex",
		"National ID (NIN)":          "nin",
		"Date of Birth (Mother)":     "",
		"Name (Mother)":              "",
	} {
		if got := heading(in); got != want {
			t.Errorf("heading(%q) = %q, want %q", in, got, want)
		}
	}
	f, err := Read("register.csv", []byte("Child name,Date of Birth (DD/MM/YYYY),Sex (M/F)\nAda Obi,01/02/2026,F\n"))
	if err != nil || len(f.Docs) != 1 || !strings.Contains(string(f.Docs[0].Raw), `"birthDate": "2026-02-01"`) {
		t.Fatalf("bracketed headings were not read: %v, %+v", err, f)
	}
	f, err = Read("register.csv", []byte("Surname,Sex,OPV (1)\nObi,F,20/03/2026\n"))
	if err != nil || len(f.Docs) != 1 || !strings.Contains(string(f.Docs[0].Raw), "IMMZ.Z.DE5") {
		t.Fatalf("parenthesized vaccine dose was not read: %v, %+v", err, f)
	}
	f, err = Read("register.csv", []byte("Name (Mother),Date of Birth (Mother),Name,Date of Birth,Sex\nMusa Eze,01/02/2000,Ada Obi,01/02/2026,F\n"))
	if err != nil || len(f.Docs) != 1 || !strings.Contains(string(f.Docs[0].Raw), "Ada Obi") || strings.Contains(string(f.Docs[0].Raw), "Musa Eze") || !strings.Contains(string(f.Docs[0].Raw), "2026-02-01") || strings.Contains(string(f.Docs[0].Raw), "2000-02-01") {
		t.Fatalf("parenthetical family fields were mistaken for the patient: %v, %+v", err, f)
	}
}

func TestRepeatedHeadingsCompareRecognizedKinds(t *testing.T) {
	f, err := Read("register.csv", []byte("Surname,Sex (M/F)\nObi,F\nSurname,Sex (F/M)\nEze,M\n"))
	if err != nil || len(f.Docs) != 2 {
		t.Fatalf("equivalent repeated headings were refused: %v, %+v", err, f)
	}
	_, err = Read("register.csv", []byte("Surname,Sex,Extra A\nObi,F,x\nSurname,Sex,Extra B\nEze,M,y\n"))
	if err == nil || !strings.Contains(err.Error(), "two tables") {
		t.Fatalf("different unknown headings were treated as equivalent: %v", err)
	}
}

func TestUnreadableRegisterCandidateIsNotOther(t *testing.T) {
	for _, heading := range []string{"Date of Birth", "Sex", "Vaccine", "National ID"} {
		_, err := Read("register.csv", []byte(heading+"\nvalue\n"))
		if err == nil || errors.Is(err, ErrOther) {
			t.Errorf("%q was left out as unrelated: %v", heading, err)
		}
	}
	for _, heading := range []string{"Name", "State", "Phone"} {
		_, err := Read("register.csv", []byte(heading+"\nvalue\n"))
		if !errors.Is(err, ErrOther) {
			t.Errorf("%q was not left out as unrelated: %v", heading, err)
		}
	}
	if _, err := Read("register.csv", []byte("item,price\nVaccine,10\n")); !errors.Is(err, ErrOther) {
		t.Errorf("price list was not left out: %v", err)
	}
	if _, err := Read("register.csv", []byte("stock,quantity\nVaccine,20\n")); !errors.Is(err, ErrOther) {
		t.Errorf("stock list was not left out: %v", err)
	}
	if _, err := Read("register.csv", []byte("Invented clinic,Monthly register\nName of Baby,Date of Birth\nAda Obi,01/02/2031\n")); err == nil || errors.Is(err, ErrOther) {
		t.Errorf("a title row hid an unreadable register: %v", err)
	}
	if _, err := Read("register.csv", []byte("item,price,Date of Birth\nVaccine,10,01/02/2031\n")); err == nil || errors.Is(err, ErrOther) {
		t.Errorf("item and price headings hid a date of birth: %v", err)
	}
}

// One quote mark left open would hide every row after it inside one cell.
func TestAnOpenQuoteHidesNobody(t *testing.T) {
	const head = "Surname,Sex,Address\n"
	for name, in := range map[string]string{
		"to the end":           "Obi,F,\"12 Broad St\nEze,X,Zikora\nAda,X,Zikora\n",
		"to another quote":     "Obi,F,\"12 Broad St\nEze,X,Zikora\"\nAda,X,Zikora\n",
		"from the first cell":  "\"Obi,F,12 Broad St\nEze,X,Zikora\"\nAda,X,Zikora\n",
		"in the middle":        "Obi,F,12 \"Broad\" St\nEze,X,\"Zikora\"\n",
		"closed in a new cell": "Obi,F,\"12 Broad St\nEze\",X,Zikora\nAda,X,Zikora\n",
	} {
		_, err := Read("", []byte(head+in))
		if err == nil || !strings.Contains(err.Error(), "line 2") || strings.Contains(err.Error(), "Zikora") {
			t.Error(name, err)
		}
	}
	if _, err := Read("", []byte("First name,Surname,Date of birth,Address,Phone,Sex\nAda,Obi,01/02/2026,\"Lagos\nBola,Ade,02/02/2026\"\n")); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Error("a short row was hidden:", err)
	}
	for _, in := range []string{ // sound registers with long addresses
		"Name,Date of birth,Address\nAda Obi,01/02/2026,\"12 Main St,\nIkeja, Lagos, Nigeria\"\n",
		"Name,Sex,Address\nAda Obi,F,\"12 Main St\nIkeja\",\n",
		"\"Register,\nWard 3, Ikeja, Lagos, 2026\"\nName,Sex\nAda Obi,F\n",
	} {
		if f, err := Read("", []byte(in)); err != nil || len(f.Docs) != 1 {
			t.Errorf("%q: %v", in, err)
		}
	}
	f, err := Read("", []byte(head+"Obi,F,\"12 Broad St,\nIkeja\"\nEze,M,\"The \"\"Old\"\" House\"\n"))
	if err != nil || len(f.Docs) != 2 || !strings.Contains(string(f.Docs[0].Raw), `St,\nIkeja`) {
		t.Error("an address on two lines is fine:", err, f)
	}
}

func TestANameThatLooksEmptyIsKept(t *testing.T) {
	f, err := Read("", []byte("First name,Middle name,Surname,Address\nNa,Nil,Null,none\n-,-,Obi,-\n"))
	if err != nil || len(f.Docs) != 2 {
		t.Fatal(err)
	}
	if got := string(f.Docs[0].Raw); !strings.Contains(got, `"Null"`) || !strings.Contains(got, `"Na"`) || !strings.Contains(got, `"Nil"`) || strings.Contains(got, "none") {
		t.Error(got)
	}
	if !strings.Contains(f.Note, "were kept") {
		t.Error("the note does not say so:", f.Note)
	}
	if got := string(f.Docs[1].Raw); strings.Contains(got, `"-"`) {
		t.Error(got)
	}
}

func TestTwoTablesAreNotReadAsOne(t *testing.T) {
	for _, in := range []string{
		"First name,Surname,Sex\nAda,Obi,F\nMusa,Bello,M\nFirst name,Surname,Sex,Date of birth\nEze,Udo,M,01/02/2026\n",
		"First name,Surname,Sex,Date of birth\nEze,Udo,M,01/02/2026\nSurname,First name,Sex\nObi,Ada,F\n",
	} {
		if _, err := Read("", []byte(in)); err == nil || !strings.Contains(err.Error(), "two tables, because rows 1 and") {
			t.Error(err)
		}
	}
	for in, want := range map[string]int{
		"State,Enugu,LGA,Aninri\nWard,Adudu,Clinic,North\nSurname,Sex\nObi,F\n": 1, // where the clinic is
		"Surname,Sex\nObi,F\nSurname,Sex\nEze,M\n":                              2, // the headings again on a new page
	} {
		if f, err := Read("", []byte(in)); err != nil || len(f.Docs) != want || strings.HasPrefix(in, "State") != strings.Contains(f.Note, "Its headings are on row 3") {
			t.Errorf("%q: %v %s", in, err, f.Note)
		}
	}
}

func TestPeopleAreNotJoinedByGuessing(t *testing.T) {
	for in, want := range map[string]int{
		"Surname,DOB,Vaccine\nObi,2026-02-01,BCG\nObi,2026-02-01,OPV 0\n":                          2, // twins with no names yet
		"Card No,Surname\nC-1,Obi\nC-1,Obi\n":                                                      2, // registered twice
		"Surname,First name,DOB,Vaccine\nObi,Ada,2026-02-01,BCG\nObi,Ada,2026-02-01,OPV 0\n":       1,
		"Surname,First name,DOB,Sex,Vaccine\nObi,Ada,2026-02-01,F,BCG\nObi,Ada,2026-02-01,M,BCG\n": 2,
	} {
		if f, err := Read("", []byte(in)); err != nil || len(f.Docs) != want {
			t.Error(in, err, len(f.Docs))
		}
	}
}

func TestExcel(t *testing.T) {
	raw, err := os.ReadFile("testdata/register.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read("register.xlsx", raw)
	if err != nil || len(f.Docs) != 2 || f.Docs[0].Label != "row 3" || !strings.Contains(f.Note, "Only the first sheet") {
		t.Fatal(err, f)
	}
	for _, want := range []string{`"birthDate": "2026-02-01"`, `"value": "8000000101"`, `"value": "12345678901"`, `"district": "en-aninri"`} {
		if !strings.Contains(string(f.Docs[0].Raw), want) {
			t.Error(want, "is not in", string(f.Docs[0].Raw))
		}
	}
	if _, err := Read("", raw[:len(raw)/2]); err == nil {
		t.Error("half a file was read")
	}
}

func packed(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range parts {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestHostileExcel(t *testing.T) {
	book := map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="r"><sheets><sheet name="a" sheetId="1" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/s.xml"/></Relationships>`,
	}
	sheet := func(s string) []byte { book["xl/worksheets/s.xml"] = s; return packed(t, book) }
	for name, x := range map[string]struct {
		raw  []byte
		want string
	}{
		"a bomb":       {sheet("<a>" + strings.Repeat(" ", maxUnpacked+10) + "</a>"), "200 MB"},
		"a far column": {sheet(`<worksheet><row r="1"><c r="XFD1" t="str"><v>x</v></c></row></worksheet>`), "500 columns"},
		"another zip":  {packed(t, map[string]string{"a.txt": "x"}), "not an Excel one"},
	} {
		if _, err := Read("", x.raw); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Error(name, err)
		}
	}
	book["xl/_rels/workbook.xml.rels"] = `<Relationships><Relationship Id="r1" Target="../../etc/passwd"/></Relationships>`
	if _, err := Read("", packed(t, book)); !errors.Is(err, ErrOther) {
		t.Error(err)
	}
}

func FuzzRead(f *testing.F) {
	for _, n := range []string{"testdata/register.csv", "testdata/register.xlsx"} {
		raw, err := os.ReadFile(n)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(raw)
	}
	f.Add([]byte(`<Patient xmlns="http://hl7.org/fhir"><name id="a"><given value="b"><extension url="c"/></given></name></Patient>`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		got, err := Read("", raw)
		if err != nil {
			return
		}
		for _, d := range got.Docs {
			if !json.Valid(d.Raw) {
				t.Fatal("made JSON that is not valid")
			}
			d.Lines(func(string, int) {})
		}
	})
}

const headed = `<row r="1"><c r="A1" t="str"><v>Surname</v></c><c r="B1" t="str"><v>Date of birth</v></c></row>`

func book(sheets ...string) map[string]string {
	parts, list, links := map[string]string{}, "", ""
	for i, s := range sheets {
		list += fmt.Sprintf(`<sheet name="s" sheetId="%d" r:id="r%d"/>`, i+1, i)
		links += fmt.Sprintf(`<Relationship Id="r%d" Target="worksheets/s%d.xml"/>`, i, i)
		parts[fmt.Sprintf("xl/worksheets/s%d.xml", i)] = `<worksheet>` + s + `</worksheet>`
	}
	parts["xl/workbook.xml"] = `<workbook xmlns:r="r"><sheets>` + list + `</sheets></workbook>`
	parts["xl/_rels/workbook.xml.rels"] = `<Relationships>` + links + `</Relationships>`
	return parts
}

func TestNoExcelCellGoesMissing(t *testing.T) {
	row := func(cell string) string {
		return headed + `<row r="2"><c r="A2" t="str"><v>Obi</v></c>` + cell + `</row>`
	}
	for name, x := range map[string]struct{ cell, want string }{
		"a formula with no answer": {`<c r="B2"><f>DATE(2099,1,1)</f></c>`, "B2"},
		"an empty answer to one":   {`<c r="B2"><f>DATE(2099,1,1)</f><v></v></c>`, "B2"},
		"another way to write it":  {`<c r="B2"><f>DATE(2099,1,1)</f><v/></c>`, "B2"},
		"a missing word":           {`<c r="B2" t="s"><v>99</v></c>`, "B2"},
		"no word":                  {`<c r="B2" t="s"><v>x</v></c>`, "B2"},
	} {
		_, err := Read("", packed(t, book(row(x.cell))))
		if err == nil || !strings.Contains(err.Error(), x.want) {
			t.Error(name, err)
		}
	}
	for name, cell := range map[string]string{"an empty answer": `<c r="B2" t="str"><f>""</f><v></v></c>`, "a blank cell": `<c r="B2" t="s"/>`} {
		if f, err := Read("", packed(t, book(row(cell)))); err != nil || len(f.Docs) != 1 {
			t.Error(name, err)
		}
	}
	notes := row(`<c r="C2"><f>A1</f></c>`) // a column nobody reads
	if f, err := Read("", packed(t, book(notes))); err != nil || !strings.Contains(f.Note, "column C onwards") {
		t.Error(err, f.Note)
	}
	other := `<row r="1"><c r="A1"><f>COUNT(A2)</f></c><c r="B1" t="str"><v>x</v></c></row>` // a summary sheet is not the register
	for _, sheets := range [][]string{{other, row("")}, {row(""), other}} {
		if f, err := Read("", packed(t, book(sheets...))); err != nil || len(f.Docs) != 1 {
			t.Error("another sheet stopped the register:", err)
		}
	}
}

func TestExcelShowsWhatAPersonSees(t *testing.T) {
	parts := book(headed + `<row r="2"><c r="A2" s="1"><v>1234567</v></c><c r="B2" s="2"><v>46000.75</v></c></row>`)
	parts["xl/styles.xml"] = `<styleSheet><numFmts><numFmt numFmtId="170" formatCode="00000000000"/></numFmts><cellXfs><xf numFmtId="0"/><xf numFmtId="170"/><xf numFmtId="22"/></cellXfs></styleSheet>`
	f, err := Read("", packed(t, parts))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(f.Docs[0].Raw) + f.Note; !strings.Contains(got, `"00001234567"`) || !strings.Contains(got, `"2025-12-09"`) || !strings.Contains(got, "Times of day") {
		t.Error(got)
	}
}

func TestAVialThatPrintsNoDayKeepsNone(t *testing.T) {
	// Excel stores 1 December 2026 for a vial printed "Dec-26" (built-in
	// format 17), and 1 January for a vial printed with the year alone. Those
	// days were never written, so they must not reach the rules.
	const firstOfDecember2026 = `<v>46357</v>`
	for name, x := range map[string]struct{ style, want, not string }{
		"month and year only": {`<xf numFmtId="17"/>`, `"2026-12"`, "2026-12-01"},
		"a full date stays":   {`<xf numFmtId="14"/>`, `"2026-12-01"`, ""},
		"a year alone":        {`<xf numFmtId="170"/>`, `"2026"`, "2026-12-01"},
	} {
		parts := book(headed + `<row r="2"><c r="A2" t="str"><v>Obi</v></c><c r="B2" s="1">` + firstOfDecember2026 + `</c></row>`)
		parts["xl/styles.xml"] = `<styleSheet><numFmts><numFmt numFmtId="170" formatCode="yyyy"/></numFmts><cellXfs><xf numFmtId="0"/>` + x.style + `</cellXfs></styleSheet>`
		f, err := Read("", packed(t, parts))
		if err != nil {
			t.Fatal(name, err)
		}
		got := string(f.Docs[0].Raw)
		if !strings.Contains(got, x.want) {
			t.Error(name, "wanted", x.want, got)
		}
		if x.not != "" && strings.Contains(got, x.not) {
			t.Error(name, "kept", x.not, got)
		}
	}
}

func TestARegisterHasALimit(t *testing.T) {
	_, err := Read("", []byte("Surname,Sex\n"+strings.Repeat("Obi,F\n", maxPeople+1)))
	if err == nil || !strings.Contains(err.Error(), "200,000") {
		t.Error(err)
	}
}

// A few bytes can point at one long text many times over.
func TestASmallExcelFileCannotMakeALargeOne(t *testing.T) {
	word := func(n int) string { return `<sst><si><t>` + strings.Repeat("1", n) + `</t></si></sst>` }
	rows := func(n, cols int) string {
		var b strings.Builder
		b.WriteString(headed)
		for i := range n {
			fmt.Fprintf(&b, `<row r="%d">`, i+2)
			b.WriteString(strings.Repeat(`<c t="s"><v>0</v></c>`, cols))
			b.WriteString(`</row>`)
		}
		return b.String()
	}
	for want, x := range map[string][2]string{"32,767": {word(256 << 10), rows(19, 20)}, "text": {word(30_000), rows(200, 100)}} {
		parts := book(x[1])
		parts["xl/sharedStrings.xml"] = x[0]
		from := time.Now()
		_, err := Read("", packed(t, parts))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Error(want, err)
		}
		if took := time.Since(from); took > 5*time.Second {
			t.Error(want, "took", took)
		}
	}
	if heading("Surname"+strings.Repeat(" ", maxHeading)) != "" {
		t.Error("a very long cell was looked up as a heading")
	}
	// The most a file may hold is still read quickly, headings and vaccine names included.
	parts := book(rows(15, 100))
	parts["xl/sharedStrings.xml"] = word(30_000)
	from := time.Now()
	if _, err := Read("", packed(t, parts)); err != nil {
		t.Error(err)
	}
	if took := time.Since(from); took > 10*time.Second {
		t.Error("it took", took)
	}
	if _, err := Read("", []byte("Surname,Sex\n"+strings.Repeat("a", 40_000)+",F\n")); err == nil || !strings.Contains(err.Error(), "32,767") {
		t.Error("a CSV cell of any length was read:", err)
	}
}

// Two registers checked together must not give two people one address.
func TestTwoRegistersShareNobody(t *testing.T) {
	const top = "First name,Surname,Date of birth,Vaccine,Date given\n"
	one, err := Read("", []byte(top+"Ada,Obi,01/02/2026,OPV 1,20/03/2026\n"))
	two, err2 := Read("", []byte(top+"Musa,Bello,01/02/2025,OPV 1,20/03/2025\n"))
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	link := func(f File) any { return parse(t, f.Docs[0].Raw)["entry"].([]any)[0].(map[string]any)["fullUrl"] }
	if link(one) == link(two) {
		t.Error("two people have one address")
	}
	if again, _ := Read("", []byte(top+"Ada,Obi,01/02/2026,OPV 1,20/03/2026\n")); link(one) != link(again) {
		t.Error("the same file gave another address")
	}
}

func TestTheSeparatorIsNotGuessedFromAddresses(t *testing.T) {
	for _, in := range []string{
		"Surname;Sex;Address\nObi;F;\"Road, Town, State, Country, Extra\"\n",
		"Surname;Sex;Address\nObi;F;Road, Town, State, Country, Extra\n",
	} {
		f, err := Read("", []byte(in))
		if err != nil || !strings.Contains(string(f.Docs[0].Raw), "Road, Town, State, Country, Extra") {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestADoseThatDisagreesWithItsNameIsNotGuessed(t *testing.T) {
	for in, coded := range map[string]bool{"OPV 1,2": false, "OPV 1,1": true, "OPV 1,": true, "OPV,2": true, "HepB 0,1": true, "HepB,0": true, "Penta 3,Dose 2": false,
		"IMMZ.Z.DE5,2": false, "IMMZ.Z.DE5,1": true, "OPV 1,2 or 3": false, "OPV 1,2 drops": true, "Penta 1,0.5 ml": true, "Penta 1,1 of 3": true, "OPV 1,01": true} {
		f, err := Read("", []byte("Surname,Vaccine,Dose\nObi,"+in+"\n"))
		if err != nil || strings.Contains(string(f.Docs[0].Raw), "coding") != coded {
			t.Errorf("%s: %v %s", in, err, f.Docs[0].Raw)
		}
	}
}

func TestXMLKeepsWhatItWasGiven(t *testing.T) {
	in := func(more string) []byte {
		return []byte(`<Patient xmlns="http://hl7.org/fhir" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="a b">` + more + `</Patient>`)
	}
	for name, more := range map[string]string{
		"an attribute round a record":    `<contained arbitrary="dropped"><Organization><id value="o"/></Organization></contained>`,
		"a document type in a narrative": `<text><status value="generated"/><h:div><!DOCTYPE x>a</h:div></text>`,
		"an instruction in a narrative":  `<text><status value="generated"/><h:div><?x y?>a</h:div></text>`,
		"a value said to be nothing":     `<active xsi:nil="true" value="true"/>`,
	} {
		if _, err := Read("", in(more)); err == nil || strings.Contains(err.Error(), "dropped") {
			t.Error(name, err)
		}
	}
	f, err := Read("", in(`<text><status value="generated"/><h:div xml:lang="en"><h:p title="&quot;a&quot;">Invented &amp; safe&#13;</h:p></h:div></text><multipleBirthInteger value="1.0"/>`))
	if err != nil {
		t.Fatal(err)
	}
	r := parse(t, f.Docs[0].Raw)
	if got := r["text"].(map[string]any)["div"]; got != `<div xmlns="http://www.w3.org/1999/xhtml" xml:lang="en"><p title="&quot;a&quot;">Invented &amp; safe&#13;</p></div>` {
		t.Error(got)
	}
	if got, ok := r["multipleBirthInteger"].(string); !ok || got != "1.0" {
		t.Error("a whole number with a point was let through:", r["multipleBirthInteger"])
	}
	lines := map[string]int{}
	f, err = Read("", in("\n<text>\n<status value=\"generated\"/>\n<h:div>Invented</h:div></text>"))
	if err != nil {
		t.Fatal(err)
	}
	f.Docs[0].Lines(func(path string, line int) { lines[path] = line })
	if lines["text"] != 2 || lines["text.div"] != 4 {
		t.Error(lines)
	}
}

func TestExcelCellsAreReadAsTheyStand(t *testing.T) {
	const top = `<row r="1"><c r="A1" t="str"><v>Surname</v></c><c r="B1" t="str"><v>Date of birth</v></c></row>`
	const styles = `<styleSheet><cellXfs><xf numFmtId="14"/></cellXfs></styleSheet>`
	read := func(cells, book1904 string) (string, error) {
		parts := book(top + `<row r="2"><c r="A2" t="str"><v>Obi</v></c>` + cells + `</row>`)
		parts["xl/styles.xml"] = styles
		if book1904 != "" {
			parts["xl/workbook.xml"] = strings.Replace(parts["xl/workbook.xml"], "<sheets>", book1904+"<sheets>", 1)
		}
		f, err := Read("", packed(t, parts))
		if err != nil {
			return "", err
		}
		s, _ := parse(t, f.Docs[0].Raw)["birthDate"].(string)
		return s, nil
	}
	if got, err := read(`<c r="B2" s="0"><v>46000.999999</v></c>`, ""); got != "2025-12-09" {
		t.Error("the last second of a day became the next day:", got, err)
	}
	if got, err := read(`<c r="B2" s="0"><v>0</v></c>`, `<workbookPr date1904="1"/>`); got != "1904-01-01" {
		t.Error(got, err)
	}
	if _, err := read(`<c r="B2" s="0"><v>46000</v></c><c r="B2" s="0"><v>46001</v></c>`, ""); err == nil || !strings.Contains(err.Error(), "row 2 holds one cell twice") {
		t.Error(err)
	}
}

// One long blank text in many cells makes a tiny file that takes a long time to read.
func TestBlankTextCountsToo(t *testing.T) {
	for want, size := range map[string]int{"32,767 characters": 1_000_000, "too much text": 32_000} {
		var cells strings.Builder
		for i := range 2_000 {
			fmt.Fprintf(&cells, `<row r="%d"><c r="A%d" t="s"><v>0</v></c></row>`, i+1, i+1)
		}
		parts := book(cells.String())
		parts["xl/sharedStrings.xml"] = `<sst><si><t xml:space="preserve">` + strings.Repeat(" ", size) + `</t></si></sst>`
		if _, err := Read("", packed(t, parts)); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(size, err)
		}
	}
}

// A row's number is part of the address its people get, so two rows cannot share one.
func TestExcelRowsComeInOrder(t *testing.T) {
	const top = `<row r="1"><c r="A1" t="str"><v>Surname</v></c><c r="B1" t="str"><v>Sex</v></c></row>`
	line := func(n int) string { return fmt.Sprintf(`<row r="%d"><c t="str"><v>Obi</v></c></row>`, n) }
	for rows, ok := range map[string]bool{line(2) + line(5): true, line(2) + line(2): false, line(3) + line(2): false} {
		if _, err := Read("", packed(t, book(top+rows))); (err == nil) != ok {
			t.Error(rows, err)
		}
	}
}

func TestARegisterFollowsNigeriaCore(t *testing.T) {
	f, err := Read("", []byte("Surname,NIN,State,LGA,Ward,Vaccine,Dose\nObi,00001234567,Enugu,Aninri,Mpu,Td,1\nEze,00001234568,Enugu,Aninri,Mpu,IMMZ.Z.DE30,\n"))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, d := range f.Docs {
		all.Write(d.Raw)
	}
	for _, want := range []string{"CodeSystem/ng-vaccine-local-cs", "CodeSystem/ng-patient-identifier-type-cs", "identifier/nin", "StructureDefinition/ng-administrative-ward", "IMMZ.Z.DE28", "IMMZ.Z.DE30"} {
		if strings.Count(all.String(), want) < 1 {
			t.Errorf("no %s in %s", want, all.String())
		}
	}
	if strings.Contains(all.String(), "nphcda.gov.ng") {
		t.Error("the older immunisation guide is still named")
	}
	if strings.Count(all.String(), `"code": "IMMZ.Z.DE30"`) != 1 {
		t.Error("a tetanus dose was read as a mosquito net")
	}
}
