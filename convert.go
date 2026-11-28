package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

// Transaction is the bank-independent intermediate form.
type Transaction struct {
	Date    time.Time
	Amount  int64 // signed yen: credit positive, debit negative
	Name    string
	Memo    string
	Balance *int64 // running balance after this transaction, if the CSV has one
}

// fitID builds a stable transaction ID from the account and the row
// contents, so re-importing the same CSV yields the same FITIDs and
// GnuCash skips the duplicates. The balance is included so that two
// legitimate rows with the same date, amount and description on the
// same day still get different IDs.
func (t *Transaction) fitID(acctID string) string {
	bal := ""
	if t.Balance != nil {
		bal = strconv.FormatInt(*t.Balance, 10)
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{
		acctID,
		t.Date.Format("2006-01-02"),
		strconv.FormatInt(t.Amount, 10),
		t.Name,
		t.Memo,
		bal,
	}, "|")))
	return hex.EncodeToString(sum[:])[:32]
}

// displayName returns the description shown in GnuCash: the bank's
// 摘要 (Name) and 摘要内容 (Memo) combined with a single space.
func (t *Transaction) displayName() string {
	if t.Memo == "" {
		return t.Name
	}
	if t.Name == "" {
		return t.Memo
	}
	return t.Name + " " + t.Memo
}

// Statement is one parsed CSV file.
type Statement struct {
	BankID   string // format id, e.g. "mufg"
	BankCode string // OFX BANKID / FID
	OrgName  string // OFX FI ORG
	Txns     []Transaction
}

// ledgerBalance returns the balance as of the latest transaction and
// its date. It copes with both ascending and descending file order.
func (s *Statement) ledgerBalance() (int64, time.Time, bool) {
	var best *Transaction
	for i := range s.Txns {
		t := &s.Txns[i]
		if t.Balance == nil {
			continue
		}
		if best == nil || !t.Date.Before(best.Date) {
			best = t
		}
	}
	if best == nil {
		return 0, time.Time{}, false
	}
	return *best.Balance, best.Date, true
}

// checkBalances verifies, when the file order is chronological
// (ascending or descending), that each running balance equals the
// neighbouring balance plus the amount. It only warns; some banks
// order rows in unexpected ways.
func (s *Statement) checkBalances() []string {
	var warns []string
	if len(s.Txns) < 2 {
		return warns
	}
	first, last := s.Txns[0], s.Txns[len(s.Txns)-1]
	switch {
	case first.Date.Before(last.Date): // ascending: balance[i] = balance[i-1] + amount[i]
		for i := 1; i < len(s.Txns); i++ {
			prev, cur := s.Txns[i-1], s.Txns[i]
			if prev.Balance == nil || cur.Balance == nil {
				continue
			}
			if *prev.Balance+cur.Amount != *cur.Balance {
				warns = append(warns, fmt.Sprintf("%s の残高が連続しません（前行残高 %d + 金額 %d != 残高 %d）",
					cur.Date.Format("2006/1/2"), *prev.Balance, cur.Amount, *cur.Balance))
			}
		}
	case last.Date.Before(first.Date): // descending: balance[i-1] = balance[i] + amount[i-1]
		for i := 1; i < len(s.Txns); i++ {
			newer, older := s.Txns[i-1], s.Txns[i]
			if newer.Balance == nil || older.Balance == nil {
				continue
			}
			if *older.Balance+newer.Amount != *newer.Balance {
				warns = append(warns, fmt.Sprintf("%s の残高が連続しません（次行残高 %d + 金額 %d != 残高 %d）",
					newer.Date.Format("2006/1/2"), *older.Balance, newer.Amount, *newer.Balance))
			}
		}
	}
	return warns
}

// parseYen parses amounts like "3,000", "-3,000", "" (empty -> 0, ok=false).
func parseYen(s string) (int64, bool, error) {
	s = strings.TrimSpace(strings.NewReplacer("，", ",", "　", "").Replace(s))
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, false, nil
	}
	if strings.ContainsAny(s, ".．") {
		f, err := strconv.ParseFloat(strings.ReplaceAll(s, "．", "."), 64)
		if err != nil || f != math.Trunc(f) {
			return 0, false, fmt.Errorf("金額 %q を整数として解釈できません", s)
		}
		return int64(f), true, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("金額 %q を解釈できません", s)
	}
	return v, true, nil
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// ---- MUFG （三菱UFJ銀行） ----

var mufgHeader = []string{"日付", "摘要", "摘要内容", "支払い金額", "預かり金額", "差引残高"}

func equalHeader(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if strings.TrimSpace(a[i]) != b[i] {
			return false
		}
	}
	return true
}

// parseMUFG parses a Mitsubishi UFJ CSV: Shift_JIS, comma separated,
// all fields quoted, payment column is money out, deposit column is
// money in, and a running balance column is present.
// Format definition: formats/mufg.yaml
func parseMUFG(r io.Reader) (*Statement, error) {
	dec := transform.NewReader(r, japanese.ShiftJIS.NewDecoder())
	cr := csv.NewReader(dec)
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("ヘッダーを読めません: %w", err)
	}
	if !equalHeader(header, mufgHeader) {
		return nil, fmt.Errorf("三菱UFJ形式のヘッダーと一致しません: %q", header)
	}

	st := &Statement{BankID: "mufg", BankCode: "0005", OrgName: "三菱UFJ銀行"}
	line := 1
	for {
		line++
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%d行目: CSVとして読めません: %w", line, err)
		}
		if len(rec) != 6 {
			return nil, fmt.Errorf("%d行目: 列数が6ではありません (%d)", line, len(rec))
		}
		if strings.TrimSpace(rec[0]) == "" {
			continue // tolerate trailing blank rows
		}
		date, err := time.Parse("2006/1/2", strings.TrimSpace(rec[0]))
		if err != nil {
			return nil, fmt.Errorf("%d行目: 日付 %q を解釈できません", line, rec[0])
		}
		debit, _, err := parseYen(rec[3])
		if err != nil {
			return nil, fmt.Errorf("%d行目: 支払い金額: %w", line, err)
		}
		credit, _, err := parseYen(rec[4])
		if err != nil {
			return nil, fmt.Errorf("%d行目: 預かり金額: %w", line, err)
		}
		bal, hasBal, err := parseYen(rec[5])
		if err != nil {
			return nil, fmt.Errorf("%d行目: 差引残高: %w", line, err)
		}
		txn := Transaction{
			Date:   date,
			Amount: credit - abs64(debit),
			Name:   strings.TrimSpace(rec[1]),
			Memo:   strings.TrimSpace(rec[2]),
		}
		if hasBal {
			txn.Balance = &bal
		}
		st.Txns = append(st.Txns, txn)
	}
	if len(st.Txns) == 0 {
		return nil, fmt.Errorf("取引が1件もありません")
	}
	return st, nil
}

// ---- Docomo SMTB Net Bank （ドコモSMTBネット銀行） ----

var smtbHeader = []string{"日付", "内容", "出金金額(円)", "入金金額(円)", "残高(円)", "メモ"}

// normalizeParens folds full-width parentheses to half-width, so a
// header written with （円） still matches one written with (円).
func normalizeParens(s string) string {
	return strings.NewReplacer("（", "(", "）", ")").Replace(s)
}

func equalHeaderNormalized(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if normalizeParens(strings.TrimSpace(a[i])) != normalizeParens(b[i]) {
			return false
		}
	}
	return true
}

// parseSMTB parses a Docomo SMTB Net Bank CSV (formerly Sumishin SBI
// Net Bank): Shift_JIS, comma separated, all fields quoted, rows in
// descending date order. The withdrawal column is stated to carry
// negative values and the deposit column positive ones; the same
// conversion as MUFG (credit - abs(debit)) is used, which yields the
// same result whether the withdrawal column is signed or not.
// A memo of "-" means "no memo".
// Format definition: formats/smtb.yaml
func parseSMTB(r io.Reader) (*Statement, error) {
	dec := transform.NewReader(r, japanese.ShiftJIS.NewDecoder())
	cr := csv.NewReader(dec)
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("ヘッダーを読めません: %w", err)
	}
	if !equalHeaderNormalized(header, smtbHeader) {
		return nil, fmt.Errorf("ドコモSMTB形式のヘッダーと一致しません: %q", header)
	}

	st := &Statement{BankID: "smtb", BankCode: "0038", OrgName: "ドコモSMTBネット銀行"}
	line := 1
	for {
		line++
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%d行目: CSVとして読めません: %w", line, err)
		}
		if len(rec) != 6 {
			return nil, fmt.Errorf("%d行目: 列数が6ではありません (%d)", line, len(rec))
		}
		if strings.TrimSpace(rec[0]) == "" {
			continue // tolerate trailing blank rows
		}
		date, err := time.Parse("2006/1/2", strings.TrimSpace(rec[0]))
		if err != nil {
			return nil, fmt.Errorf("%d行目: 日付 %q を解釈できません", line, rec[0])
		}
		debit, _, err := parseYen(rec[2])
		if err != nil {
			return nil, fmt.Errorf("%d行目: 出金金額: %w", line, err)
		}
		credit, _, err := parseYen(rec[3])
		if err != nil {
			return nil, fmt.Errorf("%d行目: 入金金額: %w", line, err)
		}
		bal, hasBal, err := parseYen(rec[4])
		if err != nil {
			return nil, fmt.Errorf("%d行目: 残高: %w", line, err)
		}
		memo := strings.TrimSpace(rec[5])
		if memo == "-" {
			memo = ""
		}
		txn := Transaction{
			Date:   date,
			Amount: credit - abs64(debit),
			Name:   strings.TrimSpace(rec[1]),
			Memo:   memo,
		}
		if hasBal {
			txn.Balance = &bal
		}
		st.Txns = append(st.Txns, txn)
	}
	if len(st.Txns) == 0 {
		return nil, fmt.Errorf("取引が1件もありません")
	}
	return st, nil
}

// detectAndParse reads the header and dispatches to a bank parser.
// The header match is the hook where further banks
// (formats/*.yaml) are added.
func detectAndParse(r io.Reader) (*Statement, error) {
	// Read everything once: detection is by header match.
	// Files are bank statements, so buffering is fine.
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	dec := transform.NewReader(strings.NewReader(string(data)), japanese.ShiftJIS.NewDecoder())
	cr := csv.NewReader(dec)
	header, err := cr.Read()
	if err == nil && equalHeader(header, mufgHeader) {
		return parseMUFG(strings.NewReader(string(data)))
	}
	if err == nil && equalHeaderNormalized(header, smtbHeader) {
		return parseSMTB(strings.NewReader(string(data)))
	}
	return nil, fmt.Errorf("対応する銀行形式を判定できませんでした（ヘッダー: %q）", header)
}
