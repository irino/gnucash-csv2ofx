# gnucash-csv2ofx

日本の銀行のCSV明細を OFX 1.02 に変換して、[GnuCash](https://gnucash.org/) に
取り込むための小さなツールです。単体のバイナリで動き、ランタイムは不要です。

GnuCash標準のCSVインポートと違い、各取引に安定した FITID を付けるため、
期間が重なる明細を再インポートしても GnuCash が重複を自動で弾きます。

## 対応銀行

| 銀行 | 形式定義 | 状態 |
|---|---|---|
| 三菱UFJ銀行 | [formats/mufg.yaml](formats/mufg.yaml) | 実装済み |
| ドコモSMTBネット銀行 | [formats/smtb.yaml](formats/smtb.yaml) | 実装済み |

銀行の判定はCSVのヘッダー行で行います。

## 使い方（Windows）

1. Release から `gnucash-csv2ofx.exe` をダウンロードします
2. `config.example.yaml` を `config.yaml` にコピーし、自分の口座に書き換えます
   （exe と同じフォルダに置くのが一番簡単です）
3. 銀行からダウンロードしたCSVを exe にドラッグ&ドロップします
   （または `gnucash-csv2ofx.exe 明細.csv`）
4. 同じフォルダにできる `.ofx` を GnuCash の
   「ファイル → インポート → OFX/QFXをインポート」で取り込みます
5. 初回だけ、OFXの口座に対応する GnuCash の口座を選んでください。
   2回目以降は GnuCash が覚えています

取引の相手科目（費用・収入）は OFX では指定できないため、GnuCash の
インポートマッチャーが摘要から学習して提案します。初回に正しく選ぶほど
次回から自動で当たるようになります。

## CSV形式で取り込む（Windows版GnuCashではこちら）

Windows版GnuCashでは、libofx側の不具合でOFX内の日本語が文字化けする
問題が確認されています（生成したOFX自体はLinux版では正常に読めます）。
その環境では、全銀行共通の統一CSV形式を使ってください。

```sh
gnucash-csv2ofx.exe --format csv 明細.csv
```

同じフォルダに `明細.gnucash.csv`（UTF-8）ができます。GnuCashでは
「ファイル → インポート → CSVから取引をインポート」で取り込みます。
初回だけ次の設定をして、プリセットとして保存してください。
2回目以降は全銀行でそのプリセットが使えます。

- 文字エンコーディング: UTF-8
- 日付形式: Y-M-D
- 列の対応: Date=日付、Account=口座、Description=説明、
  Deposit=入金、Withdrawal=出金、Balance=残高

CSVには FITID がないため、重複防止はコンバータ側で行います。
出力した取引のIDを `config.yaml` と同じフォルダの
`gnucash-csv2ofx-history.json` に記録し、期間が重なるCSVを再変換
しても出力済みの行は自動で除外されます（件数は画面に表示されます）。
出力したのに取り込み忘れた場合は `--include-duplicates` を付けると
全件を再出力できます。

## 設定ファイル

個人情報（口座識別子、GnuCashの口座名）は設定ファイルにだけ書きます。
コードや形式定義には含めません。探索順:

1. `--config` で指定したパス
2. カレントフォルダの `config.yaml`
3. exe と同じフォルダの `config.yaml`
4. `%APPDATA%\gnucash-csv2ofx\config.yaml`（Windows）/
   `~/.config/gnucash-csv2ofx/config.yaml`（Linux/macOS）

同じ銀行に口座が複数ある場合は `--account 口座id` で指定してください。

## ビルド

```sh
go build ./...            # 自分のOS向け
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o gnucash-csv2ofx.exe .
go test ./...
```

## 変換仕様（三菱UFJ銀行）

- Shift_JIS、カンマ区切り、全フィールド引用符囲み
- 支払い金額は出金としてマイナス化、預かり金額はプラス
  （金額 = 預かり − |支払い|）
- 摘要と摘要内容は半角スペースで結合して OFX NAME に入れます
  （MEMOは出力しません。OFX仕様上のNAME上限は32文字ですが、
  結合した全文を書きます）
- FITID は 口座ID＋日付＋金額＋摘要＋摘要内容＋差引残高 のハッシュ。
  残高を含むので、同日・同額・同摘要の正当な複数件も区別できます
- 出力OFXは UTF-8（ENCODING:UTF-8 / CHARSET:UTF-8）。入力CSVは
  Shift_JISのままで構いません。日付は正午JSTで出力し、
  タイムゾーン変換で日付がずれないようにしています
