package main

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWriteGnuCashCSV(t *testing.T) {
	st, err := detectAndParse(bytes.NewReader(toSJIS(t, sampleCSV)))
	if err != nil {
		t.Fatal(err)
	}
	acct := &Account{ID: "mufg-main", AcctID: "0005-1234", GnuCashAccount: "資産:銀行:三菱UFJ"}
	out, err := writeGnuCashCSV(st, acct)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.Valid(out) {
		t.Fatal("output is not valid UTF-8")
	}
	r := csv.NewReader(bytes.NewReader(out))
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 4 {
		t.Fatalf("records = %d, want header + 3", len(recs))
	}
	if strings.Join(recs[0], ",") != "Date,Account,Description,Deposit,Withdrawal,Balance" {
		t.Errorf("header = %v", recs[0])
	}
	want := []string{"2026-11-01", "資産:銀行:三菱UFJ", "口座振替 テスト電気料金", "", "3000", "4371"}
	for i, w := range want {
		if recs[1][i] != w {
			t.Errorf("row1 col%d = %q, want %q", i, recs[1][i], w)
		}
	}
	if recs[2][3] != "200000" || recs[2][4] != "" {
		t.Errorf("credit row deposit/withdrawal = %q/%q, want 200000/empty", recs[2][3], recs[2][4])
	}
}
