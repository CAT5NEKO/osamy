# osamy

Misskey向けのリンクプレビューを返すサマリープロキシです。  
Misskey内蔵のサマリープロキシを置き換えず、負荷分散・独立運用・取得失敗時の切り分けに使えます。

### 概要

- Open Graph / Twitter Card / JSON-LD / oEmbed を優先してプレビューを生成します。
- 一部のSNS・動画・音楽・ECサイトは専用処理、その他は汎用処理で取得します。
- 公式embed/oEmbedが使えるサービスは `player` を返します。
- PDF・Word・Excel・PowerPoint・ODF・EPUB・ZIP・画像・音声・動画・テキストなどの直リンクをファイルカードとして表示します。
- 文字コードは主要な日本語・中国語・韓国語系エンコーディングのフォールバックに対応します。
- Redisキャッシュとメモリキャッシュを切り替え可能です。空結果は短TTLでキャッシュします。
- 取得サイズ・同時実行数・キャッシュ件数などに上限を設け、リソース使用量を抑えます。
- 同一ドメインへのリクエスト間隔と同時実行数を制限し、相手先への負荷を抑えます。429/503時はクールダウンします。

### エンドポイント

- `GET /?url={URL}` : プレビューJSON
- `GET /health` : ヘルスチェック

### レスポンス

`title`, `icon`, `sitename`, `thumbnail`, `thumbnailStyle`, `description`, `url`, `medias`, `player`, `sensitive` を返します。  
`player` は常にオブジェクトで、URLがない場合は `url` が `null` になります。  
`thumbnailStyle` は `summary` / `summary_large_image` / `null` のいずれかです。

### 導入方法

`docker-compose-example.yml` を参考に `docker-compose.yml` を作成してください。  
各設定値の意味と推奨値は、サンプルファイルのコメントに記載しています。  
`docker compose up -d --build` 後、Misskeyの管理者設定で公開URLを指定します。例: `https://example.com/`（末尾スラッシュ必須）

### 運用上の注意

- Redisとpprofはホストへ公開しないでください。
- リバースプロキシ配下で運用する場合は、サンプルのプロキシ信頼設定を環境に合わせて設定してください。
- 取得できないサイトはベストエフォートです。
- 旧い設定ファイルを利用している場合は、同時実行数の過大設定、Redis/pprofの外部公開、プロキシ信頼設定を確認してください。
- 旧YMLでRedisのポート（例: `34165:34165`）を公開している場合は、その公開設定を削除してください。pprofはホスト省略時にloopbackへ束縛されますが、Redisの公開はコード側では防げません。
- 本番環境では、サンプルのメモリ上限設定を環境に合わせて調整してください。

### テスト

```bash
gofmt -l .
go vet ./...
go test -race ./...
go test -bench . -benchmem ./internal/infrastructure
```
