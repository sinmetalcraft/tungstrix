# tungstrix web

ADK for Go で動く tungstrix エージェントの Web UI (React + Vite SPA)。
Go の HTTP サーバが SPA を配信しつつ、API リクエストを `adk-gateway` にリバースプロキシする。
認証は **Identity-Aware Proxy (IAP)** が前段で行う前提で、Web UI 自身は認証ロジックを持たない。

## 想定構成

```
[Browser]
   ↓  (HTTPS, IAP cookie)
[Identity-Aware Proxy]
   ↓  (X-Goog-Authenticated-User-* ヘッダを付与)
[web (このサービス)]
   ├── /, /assets/*  → 埋め込み SPA を配信
   └── その他のパス  → reverse proxy
                          ↓
                     [adk-gateway]   ← AUTH_MODE=header で IAP ヘッダから userId を抽出
                          ↓          ・/run, /run_sse の userId を上書き
                                     ・/apps/{app}/users/{user_id}/... の整合性検証
                     [adk REST server (cmd/agent)]
```

ブラウザは `/me` で自分の userId を取得し、それを使って `/apps/{app}/users/{user_id}/sessions` などを呼び出す。

## ディレクトリ構成

| Path | 役割 |
| --- | --- |
| `web.go` | SPA を配信し、その他のリクエストを Gateway にプロキシする `http.Handler` |
| `cmd/web/main.go` | エントリポイント。`GATEWAY_URL`/`LISTEN_ADDR`/`LOGOUT_URL` で設定 |
| `ui/embed.go` | `//go:embed all:dist` で SPA ビルドを Go バイナリに同梱 |
| `ui/package.json`, `vite.config.ts`, `tsconfig*.json` | Vite + React 19 + TypeScript の設定 |
| `ui/src/main.tsx`, `App.tsx` | エントリ + ルートコンポーネント |
| `ui/src/api.ts` | REST + SSE クライアント (`runSSE` は POST + ReadableStream) |
| `ui/src/events.ts` | `AdkEvent → UIMessage` reducer (partial chunk のマージ) |
| `ui/src/types.ts` | ADK のモデル型と UI 用 `UIMessage` union |
| `ui/src/components/` | `Sidebar` (セッション一覧) / `ChatPane` (履歴+送信) / `Composer` / `MessageBubble` |
| `ui/src/styles.css` | スタイル一式 |
| `ui/dist/` | ビルド成果物 (Go の embed が参照) |

## 設定 (環境変数)

`web/cmd/web/main.go`:

| 変数 | デフォルト | 説明 |
| --- | --- | --- |
| `GATEWAY_URL` | (必須) | adk-gateway の URL (例: `http://127.0.0.1:8081`) |
| `LISTEN_ADDR` | `:8080` | Web サーバの Listen アドレス |
| `LOGOUT_URL` | `/?gcp-iap-mode=CLEAR_LOGIN_COOKIE` | Logout ボタンのリンク先。空文字 (`LOGOUT_URL=`) でボタン非表示 |
| `DEV_BEARER_TOKEN` | (空) | **ローカル開発専用**。指定すると全プロキシリクエストに `Authorization: Bearer <token>` を付与 |
| `DEV_USER_ID` | (空) | **ローカル開発専用**。指定すると全プロキシリクエストに `X-Goog-Authenticated-User-Id` を付与 |
| `DEV_USER_EMAIL` | (空) | **ローカル開発専用**。指定すると全プロキシリクエストに `X-Goog-Authenticated-User-Email` を付与 |

UI からは起動時に `GET /config` で `LOGOUT_URL` を取得しており、表示する/しないが切り替わる。

## ビルド

```bash
# 1) SPA をビルド (dist/ に出力 → Go の embed が拾う)
cd web/ui
npm install
npm run build

# 2) Go バイナリをビルド
cd ../..
go build -o bin/web ./web/cmd/web
```

`dist/` を再生成しないと Go バイナリには placeholder の HTML が埋め込まれるので、
リリース時は **必ず `npm run build` を先に実行** する。

## ローカル開発

ADK サーバ → Gateway → Web の3段で立ち上げる。Web は `:8080`、Gateway は `:8081`、ADK サーバは `:8000` を使う。

ADK Go v0.1.0 の `web api` サブランチャーは REST API を `/api/` 配下にマウントするため、
`ADK_UPSTREAM_URL` には末尾に `/api` を付ける点に注意。

```bash
# 1) ADK サーバ (port 8000, api サブランチャーを有効化)
go run ./cmd/agent web --port 8000 api

# 2) Gateway (port 8081, 開発用の static トークン認証)
ADK_UPSTREAM_URL=http://127.0.0.1:8000/api \
LISTEN_ADDR=:8081 \
DEV_BEARER_TOKEN=dev-secret \
DEV_USER_ID=dev-user \
DEV_USER_EMAIL=dev@example.com \
go run ./gateway/cmd/gateway
```

### 通常起動 (ビルド済み SPA を Go から配信)

ローカル開発時は `DEV_BEARER_TOKEN` を指定すると、Web サーバが Gateway へのプロキシリクエストに自動で `Authorization: Bearer ...` を付与する（本番の IAP 環境では設定しないこと）。

```bash
GATEWAY_URL=http://127.0.0.1:8081 \
LISTEN_ADDR=:8080 \
LOGOUT_URL= \
DEV_BEARER_TOKEN=dev-secret \
go run ./web/cmd/web
# → http://localhost:8080 を開く
```

`AUTH_MODE=header` で動作確認したい場合は、Gateway を `AUTH_MODE=header` で起動し、Web 側には `DEV_USER_ID=dev-user DEV_USER_EMAIL=dev@example.com` を指定する。

### Vite dev サーバで HMR (UI 開発時)

UI を頻繁にいじるときは Vite の dev サーバで開く。

```bash
# Web (Go) は上記の通り :8080 で起動しておく

cd web/ui
npm run dev
# → http://localhost:5173 を開く
```

`vite.config.ts` の proxy 設定で `/me`, `/run`, `/run_sse`, `/list-apps`,
`/apps/*`, `/config` を `http://localhost:8080` に転送している。

## 本番デプロイ (Cloud Run + IAP)

1. `Dockerfile` で multi-stage ビルド: `node:lts` で `npm ci && npm run build` →
   `golang` で `go build -tags netgo ./web/cmd/web` → distroless にコピー
2. Cloud Run にデプロイし、IAP を有効化
3. Gateway は同じ Cloud Run リビジョンに sidecar、または別サービスとしてデプロイ
4. Gateway は `AUTH_MODE=header`、Web は `LOGOUT_URL=/?gcp-iap-mode=CLEAR_LOGIN_COOKIE`
   (デフォルト) で OK

IAP は `X-Goog-Authenticated-User-Email` などをリクエストに付与する。Gateway 側で
`accounts.google.com:` プレフィックスは自動で剥がれる。

## UI の挙動

- **左: セッション一覧** — 更新時刻降順。`+ New Session` で作成。hover で出る × で削除。
- **右: チャット** — 選択中セッションの履歴を `GET /apps/{app}/users/{user_id}/sessions/{sid}` で取得し、`AdkEvent[]` を `UIMessage[]` に変換して描画。
- **送信** — テキストエリア (⌘/Ctrl + Enter で送信)。`/run_sse` を POST + ReadableStream で叩き、SSE イベントを逐次反映。
- **状態表示** — 各メッセージに `pending`/`streaming`/`done`/`failed`。送信直後は3点ドットスピナー、ストリーミング中は点滅キャレット。
- **失敗時** — 赤バナーに **リトライ** ボタン。同じテキストで `send` を再呼び出し。
- **中断** — 送信中は「送信」ボタンが「停止」に変わる。`AbortController.abort()` で SSE を打ち切る。
- **tool 呼び出し** — `functionCall` / `functionResponse` 入りイベントは折りたたみ可能なカードで表示。クリックで JSON を展開。
- **Logout** — `LOGOUT_URL` が設定されていれば左下にリンク表示。IAP 配下では `?gcp-iap-mode=CLEAR_LOGIN_COOKIE` で IAP セッションがクリアされる。

## SSE プロトコルの注意

ADK の `/run_sse` は `EventSource` 互換ではない。**POST** で、`data: {json}\n` 形式の独自フレームを返す。SPA 側は `fetch` + `ReadableStream` で `\n` 区切りに分割し、`data:` 以降を `JSON.parse` している (`ui/src/api.ts:runSSE`)。

Vite dev proxy も `accept-encoding: identity` を強制してバッファリングを抑止している (`vite.config.ts`)。

## ADK イベント → UIMessage の変換ルール (`ui/src/events.ts`)

| AdkEvent | 出力 |
| --- | --- |
| `parts[].functionCall` あり | `tool-call` バブル (折りたたみ JSON) |
| `parts[].functionResponse` あり | `tool-response` バブル |
| `parts[].text` あり、`partial=true` | 直前の同 author streaming バブルにテキストを追記 (`thought=true` は除外) |
| `parts[].text` あり、`partial=false` | 直前の streaming バブルを最終テキストで置換し `done` に確定、または新規バブル |
| 空 content + `turnComplete=true` | 直前の streaming バブルを `done` に確定 |

`user` author のイベントは履歴復元時にユーザーバブルとして展開される。

## トラブルシューティング

| 症状 | 確認点 |
| --- | --- |
| 画面が `build required` | `cd web/ui && npm run build` を実行したか |
| `401 Unauthenticated` | Gateway の `AUTH_MODE` と認証情報、Web → Gateway 経路の Authorization ヘッダ |
| `400 path user ... does not match authenticated user` | `/me` が返す userId と URL の `{user_id}` が違う。Gateway 側で再検証 |
| SSE が一気に来る／来ない | リバースプロキシのバッファリング無効化 (`accept-encoding: identity`) を再確認 |
| Logout ボタンが出ない | `LOGOUT_URL` 環境変数が空。明示的に値を入れる |
