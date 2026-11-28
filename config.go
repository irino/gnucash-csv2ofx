package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

// Account is one bank account owned by the user. This is private
// information: it lives only in config.yaml, never in the repository.
type Account struct {
	ID             string `yaml:"id"`              // local alias, e.g. mufg-main
	Bank           string `yaml:"bank"`            // format id, e.g. mufg
	AcctID         string `yaml:"acct_id"`         // OFX ACCTID; must stay stable once chosen
	AcctType       string `yaml:"acct_type"`       // CHECKING, SAVINGS, MONEYMRKT, CREDITLINE
	Currency       string `yaml:"currency"`        // e.g. JPY
	GnuCashAccount string `yaml:"gnucash_account"` // full GnuCash account path; written as the Account column in CSV output (not used in OFX)
}

type Config struct {
	Accounts []Account `yaml:"accounts"`
}

func loadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("設定ファイル %s の解析に失敗: %w", path, err)
	}
	for i, a := range cfg.Accounts {
		if a.ID == "" || a.Bank == "" || a.AcctID == "" {
			return nil, fmt.Errorf("設定ファイル %s: accounts[%d] に id / bank / acct_id は必須です", path, i)
		}
		if cfg.Accounts[i].AcctType == "" {
			cfg.Accounts[i].AcctType = "SAVINGS"
		}
		if cfg.Accounts[i].Currency == "" {
			cfg.Accounts[i].Currency = "JPY"
		}
	}
	return &cfg, nil
}

// findConfig locates config.yaml in this order:
// --config flag, current directory, executable directory,
// %APPDATA%\gnucash-csv2ofx (Windows) or ~/.config/gnucash-csv2ofx.
func findConfig(flagPath string) (string, error) {
	var candidates []string
	if flagPath != "" {
		candidates = append(candidates, flagPath)
	} else {
		if cwd, err := os.Getwd(); err == nil {
			candidates = append(candidates, filepath.Join(cwd, "config.yaml"))
		}
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), "config.yaml"))
		}
		if runtime.GOOS == "windows" {
			if appData := os.Getenv("APPDATA"); appData != "" {
				candidates = append(candidates, filepath.Join(appData, "gnucash-csv2ofx", "config.yaml"))
			}
		} else if home, err := os.UserHomeDir(); err == nil {
			candidates = append(candidates, filepath.Join(home, ".config", "gnucash-csv2ofx", "config.yaml"))
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("config.yaml が見つかりません（探索先: %s）。config.example.yaml をコピーして作成してください", strings.Join(candidates, ", "))
}

// selectAccount picks the account for a detected bank format.
// If several accounts match, accountID (--account) must disambiguate.
func (c *Config) selectAccount(bank, accountID string) (*Account, error) {
	var matches []*Account
	for i := range c.Accounts {
		a := &c.Accounts[i]
		if accountID != "" {
			if a.ID == accountID {
				if a.Bank != bank {
					return nil, fmt.Errorf("口座 %s は bank=%s で、このCSVの銀行 (%s) と一致しません", accountID, a.Bank, bank)
				}
				return a, nil
			}
			continue
		}
		if a.Bank == bank {
			matches = append(matches, a)
		}
	}
	if accountID != "" {
		return nil, fmt.Errorf("口座 id=%s が設定にありません", accountID)
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return nil, fmt.Errorf("銀行 %s の口座が設定にありません。config.yaml に追加してください", bank)
	default:
		var ids []string
		for _, m := range matches {
			ids = append(ids, m.ID)
		}
		return nil, fmt.Errorf("銀行 %s の口座が複数あります (%s)。--account で指定してください", bank, strings.Join(ids, ", "))
	}
}
