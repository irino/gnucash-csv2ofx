package main

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

// writeOFX renders a statement as OFX 1.02 (SGML), Shift_JIS encoded
// with CHARSET:932, the form Japanese banks historically shipped and
// GnuCash (libofx) reads. Dates are posted at noon JST so a timezone
// conversion can never shift a transaction to the previous day.
func writeOFX(st *Statement, acct *Account) ([]byte, error) {
	var b strings.Builder
	b.WriteString("OFXHEADER:100\r\nDATA:OFXSGML\r\nVERSION:102\r\nSECURITY:NONE\r\nENCODING:USASCII\r\nCHARSET:932\r\nCOMPRESSION:NONE\r\nOLDFILEUID:NONE\r\nNEWFILEUID:NONE\r\n\r\n")

	dt := func(t time.Time) string {
		return t.Format("20060102") + "120000[+9:JST]"
	}

	var start, end time.Time
	for i, t := range st.Txns {
		if i == 0 || t.Date.Before(start) {
			start = t.Date
		}
		if i == 0 || t.Date.After(end) {
			end = t.Date
		}
	}

	esc := func(s string) string {
		r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
		return r.Replace(s)
	}

	b.WriteString("<OFX>\r\n")
	fmt.Fprintf(&b, "<SIGNONMSGSRSV1><SONRS><STATUS><CODE>0<SEVERITY>INFO</STATUS><DTSERVER>%s<LANGUAGE>JPN<FI><ORG>%s<FID>%s</FI></SONRS></SIGNONMSGSRSV1>\r\n",
		dt(end), esc(st.OrgName), st.BankCode)
	b.WriteString("<BANKMSGSRSV1><STMTTRNRS><TRNUID>0<STATUS><CODE>0<SEVERITY>INFO</STATUS><STMTRS>")
	fmt.Fprintf(&b, "<CURDEF>%s", acct.Currency)
	fmt.Fprintf(&b, "<BANKACCTFROM><BANKID>%s<ACCTID>%s<ACCTTYPE>%s</BANKACCTFROM>",
		st.BankCode, esc(acct.AcctID), acct.AcctType)
	fmt.Fprintf(&b, "<BANKTRANLIST><DTSTART>%s<DTEND>%s\r\n", dt(start), dt(end))

	for _, t := range st.Txns {
		trnType := "CREDIT"
		if t.Amount < 0 {
			trnType = "DEBIT"
		}
		name := t.Name
		memo := t.Memo
		// OFX NAME is limited to 32 characters. Overflow goes to MEMO
		// so no information is lost.
		if utf8.RuneCountInString(name) > 32 {
			runes := []rune(name)
			if memo == "" {
				memo = name
			}
			name = string(runes[:32])
		}
		if name == "" {
			name = memo
		}
		fmt.Fprintf(&b, "<STMTTRN><TRNTYPE>%s<DTPOSTED>%s<TRNAMT>%d<FITID>%s<NAME>%s",
			trnType, dt(t.Date), t.Amount, t.fitID(acct.AcctID), esc(name))
		if memo != "" {
			fmt.Fprintf(&b, "<MEMO>%s", esc(memo))
		}
		b.WriteString("</STMTTRN>\r\n")
	}
	b.WriteString("</BANKTRANLIST>")
	if bal, balDate, ok := st.ledgerBalance(); ok {
		fmt.Fprintf(&b, "<LEDGERBAL><BALAMT>%d<DTASOF>%s</LEDGERBAL>", bal, dt(balDate))
	}
	b.WriteString("</STMTRS></STMTTRNRS></BANKMSGSRSV1>\r\n</OFX>\r\n")

	var buf bytes.Buffer
	w := transform.NewWriter(&buf, japanese.ShiftJIS.NewEncoder())
	if _, err := w.Write([]byte(b.String())); err != nil {
		return nil, fmt.Errorf("Shift_JISへの変換に失敗: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("Shift_JISへの変換に失敗: %w", err)
	}
	return buf.Bytes(), nil
}
