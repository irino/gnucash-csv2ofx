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

func convertFile(cfg *Config, accountID, outDir, path string) error {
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
	ofx, err := writeOFX(st, acct)
	if err != nil {
		return err
	}

	dir := outDir
	if dir == "" {
		dir = filepath.Dir(path)
	}
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, filepath.Ext(base)) + ".ofx"
	out := filepath.Join(dir, base)
	if err := os.WriteFile(out, ofx, 0o644); err != nil {
		return err
	}

	for _, w := range st.checkBalances() {
		fmt.Fprintf(os.Stderr, "警告: %s\n", w)
	}
	var from, to string
	if len(st.Txns) > 0 {
		min, max := st.Txns[0].Date, st.Txns[0].Date
		for _, t := range st.Txns {
			if t.Date.Before(min) {
				min = t.Date
			}
			if t.Date.After(max) {
				max = t.Date
			}
		}
		from, to = min.Format("2006/1/2"), max.Format("2006/1/2")
	}
	fmt.Printf("%s -> %s（%d件, %s〜%s, 口座: %s）\n", filepath.Base(path), out, len(st.Txns), from, to, acct.ID)
	return nil
}

func run() int {
	configPath := flag.String("config", "", "config.yaml のパス")
	accountID := flag.String("account", "", "使う口座の id（同銀行に複数口座がある場合）")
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
		if err := convertFile(cfg, *accountID, *outDir, path); err != nil {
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
