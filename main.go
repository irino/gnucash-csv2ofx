// gnucash-csv2ofx converts Japanese bank CSV statements to OFX 1.02
// for import into GnuCash. Each transaction gets a stable FITID, so
// re-importing an overlapping statement never creates duplicates.
//
// Usage:
//
//	gnucash-csv2ofx [--config config.yaml] [--account mufg-main] file.csv...
//
// On Windows the CSV files can simply be dropped onto the .exe.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func convertFile(cfg *Config, cfgPath, accountID, format string, includeDup bool, outDir, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	st, err := detectAndParse(f)
	if err != nil {
		return err
	}
	acct, err := cfg.selectAccount(st.BankID, accountID)
	if err != nil {
		return err
	}

	dir := outDir
	if dir == "" {
		dir = filepath.Dir(path)
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

	shown := st // transactions actually written out (after duplicate filtering)
	skipped := 0
	var data []byte
	var out string
	var hist *history
	var histPath string
	switch format {
	case "ofx":
		data, err = writeOFX(st, acct)
		if err != nil {
			return err
		}
		out = filepath.Join(dir, base+".ofx")
	case "csv":
		histPath = historyPath(cfgPath)
		hist, err = loadHistory(histPath)
		if err != nil {
			return err
		}
		shown, skipped = filterExported(st, hist, acct.AcctID, includeDup)
		data, err = writeGnuCashCSV(shown, acct)
		if err != nil {
			return err
		}
		out = filepath.Join(dir, base+".gnucash.csv")
	default:
		return fmt.Errorf("--format は ofx か csv を指定してください（%q）", format)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return err
	}
	if hist != nil {
		// Record what was exported only after the file is safely
		// written, so a failed write never marks rows as exported.
		for i := range shown.Txns {
			t := &shown.Txns[i]
			hist.record(acct.AcctID, t.fitID(acct.AcctID), t, filepath.Base(out))
		}
		if err := hist.save(histPath); err != nil {
			return fmt.Errorf("履歴ファイルの保存に失敗: %w", err)
		}
	}

	for _, w := range st.checkBalances() {
		fmt.Fprintf(os.Stderr, "警告: %s\n", w)
	}
	var from, to string
	if len(shown.Txns) > 0 {
		min, max := shown.Txns[0].Date, shown.Txns[0].Date
		for _, t := range shown.Txns {
			if t.Date.Before(min) {
				min = t.Date
			}
			if t.Date.After(max) {
				max = t.Date
			}
		}
		from, to = min.Format("2006/1/2"), max.Format("2006/1/2")
	}
	note := ""
	if skipped > 0 {
		note = fmt.Sprintf("、%d件は出力済みのため除外", skipped)
	}
	fmt.Printf("%s -> %s（%d件, %s〜%s, 口座: %s%s）\n", filepath.Base(path), out, len(shown.Txns), from, to, acct.ID, note)
	return nil
}

func run() int {
	configPath := flag.String("config", "", "config.yaml のパス")
	accountID := flag.String("account", "", "使う口座の id（同銀行に複数口座がある場合）")
	format := flag.String("format", "ofx", "出力形式: ofx | csv（GnuCash統一CSV）")
	includeDup := flag.Bool("include-duplicates", false, "CSV形式で、出力済みの取引も再出力する")
	outDir := flag.String("out-dir", "", "出力先フォルダ（既定: CSVと同じフォルダ）")
	noPause := flag.Bool("no-pause", false, "Windowsで終了前にキー入力待ちをしない")
	flag.Parse()

	// When dropped onto the .exe on Windows the console closes as soon
	// as the program exits, so wait for Enter to let the user read the
	// result (or the error).
	defer func() {
		if runtime.GOOS == "windows" && !*noPause {
			fmt.Print("Enterキーで終了します...")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
	}()

	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "使い方: gnucash-csv2ofx [--config config.yaml] [--account 口座id] ファイル.csv...")
		return 2
	}

	cfgFile, err := findConfig(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "エラー:", err)
		return 1
	}
	cfg, err := loadConfig(cfgFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "エラー:", err)
		return 1
	}

	failed := false
	for _, path := range flag.Args() {
		if err := convertFile(cfg, cfgFile, *accountID, *format, *includeDup, *outDir, path); err != nil {
			fmt.Fprintf(os.Stderr, "エラー: %s: %v\n", path, err)
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run())
}
