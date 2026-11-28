package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestHistoryFilterAndRoundTrip(t *testing.T) {
	st, err := detectAndParse(bytes.NewReader(toSJIS(t, sampleCSV)))
	if err != nil {
		t.Fatal(err)
	}
	const acctID = "0005-1234"
	h := &history{Accounts: map[string]map[string]historyEntry{}}

	kept, skipped := filterExported(st, h, acctID, false)
	if len(kept.Txns) != 3 || skipped != 0 {
		t.Fatalf("first pass: kept=%d skipped=%d, want 3/0", len(kept.Txns), skipped)
	}
	for i := range kept.Txns {
		tx := &kept.Txns[i]
		h.record(acctID, tx.fitID(acctID), tx, "out.gnucash.csv")
	}

	kept, skipped = filterExported(st, h, acctID, false)
	if len(kept.Txns) != 0 || skipped != 3 {
		t.Errorf("second pass: kept=%d skipped=%d, want 0/3", len(kept.Txns), skipped)
	}

	kept, skipped = filterExported(st, h, acctID, true)
	if len(kept.Txns) != 3 || skipped != 0 {
		t.Errorf("include-duplicates: kept=%d skipped=%d, want 3/0", len(kept.Txns), skipped)
	}

	path := filepath.Join(t.TempDir(), "gnucash-csv2ofx-history.json")
	if err := h.save(path); err != nil {
		t.Fatal(err)
	}
	h2, err := loadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if !h2.exported(acctID, st.Txns[0].fitID(acctID)) {
		t.Error("saved history lost an entry")
	}

	h3, err := loadHistory(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if h3.exported(acctID, "anything") {
		t.Error("missing history file should yield an empty history")
	}
}
