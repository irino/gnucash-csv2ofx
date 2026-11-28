package main

import (
	"bytes"
	"testing"
)

// Descending order (newest first). The withdrawal column is tested
// both ways: "-500" (signed, as stated) and "1,000" (unsigned).
// Balance chain: 500 -(1,000)-> -500 +(3,000)-> 2,500 -(500)-> 2,000.
const smtbSampleCSV = `"日付","内容","出金金額(円)","入金金額(円)","残高(円)","メモ"
"2026/11/27","テスト出金","-500","","2,000","-"
"2026/11/26","テスト入金","","3,000","2,500","テストメモ"
"2026/11/25","テスト出金2","1,000","","-500","-"
`

func TestParseSMTB(t *testing.T) {
	st, err := detectAndParse(bytes.NewReader(toSJIS(t, smtbSampleCSV)))
	if err != nil {
		t.Fatal(err)
	}
	if st.BankID != "smtb" {
		t.Fatalf("bank = %q, want smtb", st.BankID)
	}
	if st.BankCode != "0038" {
		t.Errorf("bank code = %q, want 0038", st.BankCode)
	}
	if len(st.Txns) != 3 {
		t.Fatalf("txns = %d, want 3", len(st.Txns))
	}
	if st.Txns[0].Amount != -500 {
		t.Errorf("signed debit amount = %d, want -500", st.Txns[0].Amount)
	}
	if st.Txns[1].Amount != 3000 {
		t.Errorf("credit amount = %d, want 3000", st.Txns[1].Amount)
	}
	if st.Txns[2].Amount != -1000 {
		t.Errorf("unsigned debit amount = %d, want -1000", st.Txns[2].Amount)
	}
	if st.Txns[0].Memo != "" {
		t.Errorf("memo %q should be empty for \"-\"", st.Txns[0].Memo)
	}
	if st.Txns[1].Memo != "テストメモ" {
		t.Errorf("memo = %q, want テストメモ", st.Txns[1].Memo)
	}
	if got := st.Txns[1].displayName(); got != "テスト入金 テストメモ" {
		t.Errorf("display name = %q", got)
	}
	bal, _, ok := st.ledgerBalance()
	if !ok || bal != 2000 {
		t.Errorf("ledger balance = %d, %v; want 2000 (latest date, not last row)", bal, ok)
	}
	if warns := st.checkBalances(); len(warns) != 0 {
		t.Errorf("unexpected balance warnings (descending): %v", warns)
	}
}

func TestParseSMTBFullWidthParens(t *testing.T) {
	const fullWidth = `"日付","内容","出金金額（円）","入金金額（円）","残高（円）","メモ"
"2026/11/27","テスト出金","-500","","2,000","-"
`
	st, err := detectAndParse(bytes.NewReader(toSJIS(t, fullWidth)))
	if err != nil {
		t.Fatal(err)
	}
	if st.BankID != "smtb" || len(st.Txns) != 1 {
		t.Errorf("full-width header: bank=%q txns=%d, want smtb/1", st.BankID, len(st.Txns))
	}
}
