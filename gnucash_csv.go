package main

import (
	"bytes"
	"encoding/csv"
	"strconv"
)

// gnuCashCSVHeader is the single unified column layout emitted for
// every bank in CSV mode. In GnuCash's CSV importer, map the columns
// once (Date, Account, Description, Deposit, Withdrawal, Balance),
// set the encoding to UTF-8 and the date format to Y-M-D, and save it
// as a preset; the same preset then works for all banks.
var gnuCashCSVHeader = []string{"Date", "Account", "Description", "Deposit", "Withdrawal", "Balance"}

// writeGnuCashCSV renders a statement in the unified GnuCash CSV
// format (UTF-8). Unlike OFX, the CSV importer does not go through
// libofx, so Japanese descriptions survive on the Windows build of
// GnuCash. The Account column carries the full GnuCash account path
// from the config, so the account does not have to be picked in the
// importer each time.
func writeGnuCashCSV(st *Statement, acct *Account) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(gnuCashCSVHeader); err != nil {
		return nil, err
	}
	for _, t := range st.Txns {
		var deposit, withdrawal, balance string
		if t.Amount > 0 {
			deposit = strconv.FormatInt(t.Amount, 10)
		} else if t.Amount < 0 {
			withdrawal = strconv.FormatInt(-t.Amount, 10)
		}
		if t.Balance != nil {
			balance = strconv.FormatInt(*t.Balance, 10)
		}
		rec := []string{
			t.Date.Format("2006-01-02"),
			acct.GnuCashAccount,
			t.displayName(),
			deposit,
			withdrawal,
			balance,
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
