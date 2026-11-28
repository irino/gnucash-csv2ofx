package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// The CSV importer has no equivalent of OFX's FITID duplicate
// detection, so in CSV mode the converter keeps its own record of
// what it has already exported. Re-converting an overlapping bank
// CSV then exports only the new rows. The history lives next to
// config.yaml (outside the repository, like the config itself) as
// gnucash-csv2ofx-history.json. It records hashes (FITIDs), never
// descriptions or amounts beyond the transaction date.

type historyEntry struct {
	Date       string `json:"date"`        // transaction date, YYYY-MM-DD
	ExportedAt string `json:"exported_at"` // RFC3339 timestamp of the export
	File       string `json:"file"`        // output file the row was exported to
}

type history struct {
	Accounts map[string]map[string]historyEntry `json:"accounts"` // acct_id -> fitid -> entry
}

func historyPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "gnucash-csv2ofx-history.json")
}

func loadHistory(path string) (*history, error) {
	h := &history{Accounts: map[string]map[string]historyEntry{}}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, h); err != nil {
		return nil, fmt.Errorf("履歴ファイル %s の解析に失敗: %w", path, err)
	}
	if h.Accounts == nil {
		h.Accounts = map[string]map[string]historyEntry{}
	}
	return h, nil
}

func (h *history) save(path string) error {
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (h *history) exported(acctID, fitID string) bool {
	_, ok := h.Accounts[acctID][fitID]
	return ok
}

func (h *history) record(acctID, fitID string, t *Transaction, outFile string) {
	m := h.Accounts[acctID]
	if m == nil {
		m = map[string]historyEntry{}
		h.Accounts[acctID] = m
	}
	m[fitID] = historyEntry{
		Date:       t.Date.Format("2006-01-02"),
		ExportedAt: time.Now().Format(time.RFC3339),
		File:       outFile,
	}
}

// filterExported splits a statement into the transactions that still
// need exporting and the count of rows already exported before. With
// includeDuplicates=true nothing is filtered out. The returned
// statement shares the BankID/BankCode/OrgName of the input.
func filterExported(st *Statement, h *history, acctID string, includeDuplicates bool) (*Statement, int) {
	if includeDuplicates {
		return st, 0
	}
	out := &Statement{BankID: st.BankID, BankCode: st.BankCode, OrgName: st.OrgName}
	skipped := 0
	for _, t := range st.Txns {
		if h.exported(acctID, t.fitID(acctID)) {
			skipped++
			continue
		}
		out.Txns = append(out.Txns, t)
	}
	return out, skipped
}
