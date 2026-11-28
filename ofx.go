package main

import (
	"fmt"
	"strings"
	"time"
)

// writeOFX renders a statement as OFX 1.02 (SGML), UTF-8 encoded
// (ENCODING:UTF-8 / CHARSET:UTF-8). The input CSVs are Shift_JIS, but
// the OFX output is UTF-8: a Shift_JIS (CHARSET:932) build did not
// import correctly into GnuCash. Dates are posted at noon JST so a
// timezone conversion can never shift a transaction to the previous
// day.
func writeOFX(st *Statement, acct *Account) ([]byte, error) {
	var b strings.Builder
	b.WriteString("OFXHEADER:100\r\nDATA:OFXSGML\r\nVERSION:102\r\nSECURITY:NONE\r\nENCODING:UTF-8\r\nCHARSET:UTF-8\r\nCOMPRESSION:NONE\r\nOLDFILEUID:NONE\r\nNEWFILEUID:NONE\r\n\r\n")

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
		// 摘要 (Name) and 摘要内容 (Memo) are combined into NAME, so
		// both appear in the description field of the GnuCash
		// register; no MEMO element is emitted. The OFX spec limits
		// NAME to 32 characters, but the full combined text is
		// written by request — importers enforcing the limit may
		// truncate it.
		name := t.displayName()
		fmt.Fprintf(&b, "<STMTTRN><TRNTYPE>%s<DTPOSTED>%s<TRNAMT>%d<FITID>%s<NAME>%s",
			trnType, dt(t.Date), t.Amount, t.fitID(acct.AcctID), esc(name))
		b.WriteString("</STMTTRN>\r\n")
	}
	b.WriteString("</BANKTRANLIST>")
	if bal, balDate, ok := st.ledgerBalance(); ok {
		fmt.Fprintf(&b, "<LEDGERBAL><BALAMT>%d<DTASOF>%s</LEDGERBAL>", bal, dt(balDate))
	}
	b.WriteString("</STMTRS></STMTTRNRS></BANKMSGSRSV1>\r\n</OFX>\r\n")

	return []byte(b.String()), nil
}
