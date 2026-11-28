package main

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

func toSJIS(t *testing.T, s string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := transform.NewWriter(&buf, japanese.ShiftJIS.NewEncoder())
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const sampleCSV = `"日付","摘要","摘要内容","支払い金額","預かり金額","差引残高"
"2026/11/1","口座振替","テスト電気料金","3,000","","4,371"
"2026/11/2","振込","テスト給与","","200,000","204,371"
"2026/11/2","口座振替","テスト電気料金","3,000","","201,371"
`

func TestParseMUFG(t *testing.T) {
	st, err := detectAndParse(bytes.NewReader(toSJIS(t, sampleCSV)))
	if err != nil {
		t.Fatal(err)
	}
	if st.BankID != "mufg" {
		t.Fatalf("bank = %q, want mufg", st.BankID)
	}
	if len(st.Txns) != 3 {
		t.Fatalf("txns = %d, want 3", len(st.Txns))
	}
	if st.Txns[0].Amount != -3000 {
		t.Errorf("debit amount = %d, want -3000", st.Txns[0].Amount)
	}
	if st.Txns[1].Amount != 200000 {
		t.Errorf("credit amount = %d, want 200000", st.Txns[1].Amount)
	}
	if st.Txns[0].Name != "口座振替" || st.Txns[0].Memo != "テスト電気料金" {
		t.Errorf("name/memo = %q/%q", st.Txns[0].Name, st.Txns[0].Memo)
	}
	bal, _, ok := st.ledgerBalance()
	if !ok || bal != 201371 {
		t.Errorf("ledger balance = %d, %v; want 201371", bal, ok)
	}
	if warns := st.checkBalances(); len(warns) != 0 {
		t.Errorf("unexpected balance warnings: %v", warns)
	}
}

func TestFITIDStableAndUnique(t *testing.T) {
	st, err := detectAndParse(bytes.NewReader(toSJIS(t, sampleCSV)))
	if err != nil {
		t.Fatal(err)
	}
	st2, err := detectAndParse(bytes.NewReader(toSJIS(t, sampleCSV)))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i := range st.Txns {
		id1 := st.Txns[i].fitID("0005-1234")
		id2 := st2.Txns[i].fitID("0005-1234")
		if id1 != id2 {
			t.Errorf("FITID not stable at %d: %s != %s", i, id1, id2)
		}
		if seen[id1] {
			t.Errorf("duplicate FITID %s (rows 0 and 2 differ only by balance and must not collide)", id1)
		}
		seen[id1] = true
	}
	if other := st.Txns[0].fitID("0005-9999"); other == st.Txns[0].fitID("0005-1234") {
		t.Error("FITID must differ between accounts")
	}
}

func TestWriteOFX(t *testing.T) {
	st, err := detectAndParse(bytes.NewReader(toSJIS(t, sampleCSV)))
	if err != nil {
		t.Fatal(err)
	}
	acct := &Account{ID: "mufg-main", Bank: "mufg", AcctID: "0005-1234", AcctType: "SAVINGS", Currency: "JPY"}
	out, err := writeOFX(st, acct)
	if err != nil {
		t.Fatal(err)
	}
	// Output must be UTF-8 (the Shift_JIS build did not import into GnuCash).
	if !utf8.Valid(out) {
		t.Fatal("OFX output is not valid UTF-8")
	}
	dec := string(out)
	for _, want := range []string{
		"OFXHEADER:100", "ENCODING:UTF-8", "CHARSET:UTF-8",
		"<BANKID>0005", "<ACCTID>0005-1234",
		"<TRNTYPE>DEBIT", "<TRNAMT>-3000",
		"<TRNTYPE>CREDIT", "<TRNAMT>200000",
		"<NAME>口座振替 テスト電気料金", "<NAME>振込 テスト給与",
		"<BALAMT>201371",
		"<DTPOSTED>20261101120000[+9:JST]",
	} {
		if !strings.Contains(dec, want) {
			t.Errorf("OFX output missing %q", want)
		}
	}
	if strings.Count(dec, "<STMTTRN>") != 3 {
		t.Errorf("STMTTRN count = %d, want 3", strings.Count(dec, "<STMTTRN>"))
	}
	if strings.Contains(dec, "<MEMO>") {
		t.Error("MEMO must not be emitted; 摘要内容 belongs in NAME")
	}
}

func TestParseYen(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"3,000", 3000, true},
		{"-3,000", -3000, true},
		{"", 0, false},
		{" 12,345 ", 12345, true},
	}
	for _, c := range cases {
		got, ok, err := parseYen(c.in)
		if err != nil {
			t.Fatalf("parseYen(%q): %v", c.in, err)
		}
		if got != c.want || ok != c.ok {
			t.Errorf("parseYen(%q) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
